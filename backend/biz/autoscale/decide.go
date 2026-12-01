package autoscale

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// BootTimeout is how long a policy node may stay without its first
	// heartbeat before the controller gives up on it and replaces it.
	BootTimeout = 15 * time.Minute
	// UnhealthyTimeout is how long a policy node may stay offline while its
	// instance still exists before it is replaced.
	UnhealthyTimeout = 10 * time.Minute
	// LostGrace protects freshly created instances that the cloud list API
	// may not return yet.
	LostGrace = 3 * time.Minute
	// MaxBackoff bounds the wait between failed scale-up attempts.
	MaxBackoff = 6 * time.Hour
)

// NodeView is what the decision logic knows about one cloud scanner node.
type NodeView struct {
	NodeID     uint      `json:"node_id"`
	Name       string    `json:"name"`
	AccountID  uint      `json:"account_id"`
	InstanceID string    `json:"instance_id"`
	Region     string    `json:"region"`
	Managed    bool      `json:"managed"`
	Status     string    `json:"status"`
	Busy       bool      `json:"busy"`
	CreatedAt  time.Time `json:"created_at"`
	// LastSeen is the last heartbeat (zero if none yet).
	LastSeen time.Time `json:"last_seen"`
	// IdleSince is when the node last had work (or came up, if it never had).
	IdleSince time.Time `json:"idle_since"`
	// CloudState is the instance state from the cloud list: "" when the list
	// was not available, "missing" when the instance is not listed.
	CloudState string `json:"cloud_state"`
	// Disabled is true when an operator has taken the node out of the work
	// pool. Disabled nodes stay online for heartbeats but are not assigned
	// new work and do not count toward auto-scale capacity.
	Disabled bool `json:"disabled"`
}

// State is the input of Decide.
type State struct {
	Now         time.Time
	Policy      Policy
	Nodes       []NodeView
	QueuedTasks int
	// ListOK is true when the cloud instance list for the policy account
	// was fetched this round, so CloudState values are meaningful.
	ListOK bool
}

// NodeAction is one node the controller should act on.
type NodeAction struct {
	NodeView
	Reason string `json:"reason"`
}

// Plan is the output of Decide: what the controller should do now.
type Plan struct {
	Online        int          `json:"online"`
	Booting       int          `json:"booting"`
	ManagedLive   int          `json:"managed_live"`
	Desired       int          `json:"desired"`
	QueuedTasks   int          `json:"queued_tasks"`
	InWindow      bool         `json:"in_window"`
	ScaleUp       int          `json:"scale_up"`
	ScaleUpReason string       `json:"scale_up_reason,omitempty"`
	Lost          []NodeAction `json:"lost"`
	Terminate     []NodeAction `json:"terminate"`
	Notes         []string     `json:"notes"`
}

// deadStates are cloud instance states that will never run a scanner again
// without a manual start (Tencent CVM and AWS EC2 names).
var deadStates = map[string]bool{
	"missing": true, "STOPPED": true, "STOPPING": true, "SHUTDOWN": true, "TERMINATING": true, "LAUNCH_FAILED": true,
	"stopped": true, "stopping": true, "terminated": true, "shutting-down": true,
}

// IsDeadState reports whether a cloud instance state means the node is gone.
func IsDeadState(s string) bool { return deadStates[s] }

// ParseClock parses "HH:MM" into minutes after midnight.
func ParseClock(s string) (int, bool) {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, e1 := strconv.Atoi(parts[0])
	m, e2 := strconv.Atoi(parts[1])
	if e1 != nil || e2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// InWindow reports whether now falls in the policy schedule. An empty or
// invalid window means always on; a window may wrap past midnight.
func InWindow(p Policy, now time.Time) bool {
	a, ok1 := ParseClock(p.ScheduleStart)
	b, ok2 := ParseClock(p.ScheduleEnd)
	if !ok1 || !ok2 || a == b {
		return true
	}
	cur := now.Hour()*60 + now.Minute()
	if a < b {
		return cur >= a && cur < b
	}
	return cur >= a || cur < b
}

// Backoff returns how long to wait after the n-th consecutive scale-up
// failure. Billing and credential errors cannot fix themselves quickly, so
// they start at 30 minutes; other errors start at the cooldown.
func Backoff(fails int, cooldown time.Duration, errMsg string) time.Duration {
	base := cooldown
	if base < time.Minute {
		base = time.Minute
	}
	if IsPersistentError(errMsg) && base < 30*time.Minute {
		base = 30 * time.Minute
	}
	if fails < 1 {
		fails = 1
	}
	d := base
	for i := 1; i < fails && d < MaxBackoff; i++ {
		d *= 2
	}
	if d > MaxBackoff {
		d = MaxBackoff
	}
	return d
}

// IsPersistentError matches provider errors that need the user to act
// (top up, fix keys or quota) rather than a quick retry.
func IsPersistentError(msg string) bool {
	low := strings.ToLower(msg)
	for _, k := range []string{"insufficientbalance", "insufficient balance", "authfailure", "authentication failed", "unauthorized",
		"quota", "limitexceeded", "invalidclienttokenid", "signaturedoesnotmatch", "credentials are missing", "not set"} {
		if strings.Contains(low, k) {
			return true
		}
	}
	return false
}

// Decide is the pure decision function of the controller: given the current
// state it returns which nodes are lost, which instances to terminate and how
// many to provision. It never acts itself.
func Decide(s State) Plan {
	p := s.Policy
	now := s.Now
	plan := Plan{QueuedTasks: s.QueuedTasks, InWindow: InWindow(p, now), Lost: []NodeAction{}, Terminate: []NodeAction{}, Notes: []string{}}
	if !p.Enabled {
		plan.Notes = append(plan.Notes, "policy is disabled")
	}
	gone := map[uint]bool{}

	// 1. Instances that disappeared or stopped: the node is lost and its
	// tasks are requeued. Stopped instances we own are also terminated so
	// they stop billing for disks.
	for _, n := range s.Nodes {
		if !s.ListOK || n.InstanceID == "" || n.AccountID != p.AccountID || now.Sub(n.CreatedAt) < LostGrace {
			continue
		}
		if !IsDeadState(n.CloudState) {
			continue
		}
		// A manual node missing from the name-filtered list may simply have
		// been renamed; its heartbeat timeout still covers it.
		if n.CloudState == "missing" && !n.Managed {
			continue
		}
		gone[n.NodeID] = true
		why := fmt.Sprintf("instance %s is %s", n.InstanceID, strings.ToLower(n.CloudState))
		if n.CloudState == "missing" {
			why = fmt.Sprintf("instance %s no longer exists", n.InstanceID)
		}
		if n.Status != "offline" || n.Managed {
			plan.Lost = append(plan.Lost, NodeAction{NodeView: n, Reason: why})
		}
		if n.Managed && n.CloudState != "missing" && p.Enabled {
			plan.Terminate = append(plan.Terminate, NodeAction{NodeView: n, Reason: why})
		}
	}

	// 2. Policy nodes that never came up or stopped sending heartbeats.
	for _, n := range s.Nodes {
		if !n.Managed || gone[n.NodeID] || !p.Enabled || n.AccountID != p.AccountID {
			continue
		}
		switch {
		case n.Status == "unknown" && n.LastSeen.IsZero() && now.Sub(n.CreatedAt) > BootTimeout:
			gone[n.NodeID] = true
			plan.Terminate = append(plan.Terminate, NodeAction{NodeView: n, Reason: fmt.Sprintf("no heartbeat within %d min of creation", int(BootTimeout.Minutes()))})
		case n.Status == "offline" && !n.LastSeen.IsZero() && now.Sub(n.LastSeen) > UnhealthyTimeout:
			gone[n.NodeID] = true
			plan.Terminate = append(plan.Terminate, NodeAction{NodeView: n, Reason: fmt.Sprintf("offline for more than %d min", int(UnhealthyTimeout.Minutes()))})
		}
	}

	var onlineNodes []NodeView
	for _, n := range s.Nodes {
		if gone[n.NodeID] {
			continue
		}
		if n.Managed {
			plan.ManagedLive++
		}
		switch {
		case n.Status == "online" && !n.Disabled:
			plan.Online++
			onlineNodes = append(onlineNodes, n)
		case n.Managed && n.Status != "offline":
			plan.Booting++
		}
	}

	// 3. Desired size: the minimum inside the schedule window, raised to one
	// node when tasks are waiting and nothing can run them.
	desired := p.MinNodes
	if !plan.InWindow {
		desired = 0
		plan.Notes = append(plan.Notes, "outside the schedule window")
	} else if desired < 1 && s.QueuedTasks > 0 && p.MaxNodes >= 1 {
		desired = 1
	}
	if desired > p.MaxNodes {
		desired = p.MaxNodes
	}
	plan.Desired = desired
	if !p.Enabled {
		return plan
	}

	// 4. Scale up.
	have := plan.Online + plan.Booting
	if have < desired {
		need := desired - have
		capLeft := p.MaxInstances - plan.ManagedLive
		maxLeft := p.MaxNodes - have
		up := minInt(need, minInt(capLeft, maxLeft))
		switch {
		case up <= 0:
			plan.Notes = append(plan.Notes, fmt.Sprintf("need %d more node(s) but the instance cap (%d) is reached", need, p.MaxInstances))
		case p.NextAttemptAt != nil && now.Before(*p.NextAttemptAt):
			plan.Notes = append(plan.Notes, fmt.Sprintf("backing off after %d failure(s)", p.FailCount))
		case p.LastScaleUpAt != nil && now.Sub(*p.LastScaleUpAt) < time.Duration(p.ScaleUpCooldownMin)*time.Minute:
			plan.Notes = append(plan.Notes, fmt.Sprintf("in the %d min scale-up cooldown", p.ScaleUpCooldownMin))
		default:
			plan.ScaleUp = up
			plan.ScaleUpReason = fmt.Sprintf("%d online + %d starting < desired %d", plan.Online, plan.Booting, desired)
			if up < need {
				plan.Notes = append(plan.Notes, fmt.Sprintf("limited to %d by the instance cap or max nodes", up))
			}
		}
		return plan
	}

	// 5. Scale down: only idle nodes the policy owns, newest first.
	var idle []NodeView
	for _, n := range onlineNodes {
		if n.Managed && !n.Busy && n.AccountID == p.AccountID {
			idle = append(idle, n)
		}
	}
	sort.Slice(idle, func(i, j int) bool { return idle[i].CreatedAt.After(idle[j].CreatedAt) })
	remaining := plan.Online
	picked := map[uint]bool{}
	for _, n := range idle {
		if remaining <= p.MaxNodes {
			break
		}
		picked[n.NodeID] = true
		remaining--
		plan.Terminate = append(plan.Terminate, NodeAction{NodeView: n, Reason: fmt.Sprintf("%d online > max %d", plan.Online, p.MaxNodes)})
	}
	if remaining > p.MaxNodes {
		plan.Notes = append(plan.Notes, "above max nodes, but the extra nodes are busy or not owned by the policy")
	}
	if p.ScaleDownEnabled && s.QueuedTasks == 0 && p.IdleTimeoutMin > 0 {
		timeout := time.Duration(p.IdleTimeoutMin) * time.Minute
		for _, n := range idle {
			if picked[n.NodeID] || remaining <= desired {
				continue
			}
			if !n.IdleSince.IsZero() && now.Sub(n.IdleSince) >= timeout {
				remaining--
				plan.Terminate = append(plan.Terminate, NodeAction{NodeView: n, Reason: fmt.Sprintf("idle for more than %d min", p.IdleTimeoutMin)})
			}
		}
	}
	return plan
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
