package autoscale

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudnode"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// Provider is the cloud surface the controller needs. The default one goes
// through the same cloudnode.Dispatch path as POST /cloud/provision; tests
// use a fake.
type Provider interface {
	List(ctx context.Context, a cloudaccount.Account, region string) ([]cloudnode.Instance, error)
	Provision(ctx context.Context, a cloudaccount.Account, region, hostRule string, count int) ([]cloudnode.Result, error)
	Terminate(ctx context.Context, a cloudaccount.Account, items []cloudnode.Instance) error
}

// UserDataSource builds the cloud-init for new nodes from the current
// platform settings, or explains why nodes cannot be dispatched yet.
type UserDataSource func(db *gorm.DB) (cloudnode.UserDataFunc, error)

// DispatchProvider is the production Provider.
type DispatchProvider struct {
	DB        *gorm.DB
	NewDriver cloudnode.DriverFactory
	UserData  UserDataSource
}

func (d DispatchProvider) List(ctx context.Context, a cloudaccount.Account, region string) ([]cloudnode.Instance, error) {
	items, errs := cloudnode.ListInstances(ctx, []cloudaccount.Account{a}, cloudnode.Options{Region: region, NewDriver: d.NewDriver})
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s", errs[0].Error)
	}
	return items, nil
}

func (d DispatchProvider) Provision(ctx context.Context, a cloudaccount.Account, region, rule string, count int) ([]cloudnode.Result, error) {
	ud, err := d.UserData(d.DB)
	if err != nil {
		return nil, err
	}
	return cloudnode.Dispatch(ctx, d.DB, []cloudaccount.Account{a}, cloudnode.Options{
		Region: region, HostRule: rule, Count: count, NewDriver: d.NewDriver, UserData: ud,
	}), nil
}

func (d DispatchProvider) Terminate(ctx context.Context, a cloudaccount.Account, items []cloudnode.Instance) error {
	for i := range items {
		items[i].AccountID = a.ID
	}
	errs := cloudnode.Terminate(ctx, map[uint]cloudaccount.Account{a.ID: a}, items, cloudnode.Options{NewDriver: d.NewDriver})
	if len(errs) > 0 {
		return fmt.Errorf("%s", errs[0].Error)
	}
	return nil
}

// Controller runs the policy.
type Controller struct {
	DB       *gorm.DB
	Provider Provider
	Redis    *redis.Client
	Interval time.Duration
	Now      func() time.Time

	mu       sync.Mutex
	owner    string
	started  bool
	lockHeld bool
}

const lockKey = "nextassets:autoscale:leader"

func (c *Controller) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Start launches the background loop once. Only the instance holding the
// Redis leader lock acts, so several backend replicas are safe.
func (c *Controller) Start() {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	host, _ := os.Hostname()
	c.owner = fmt.Sprintf("%s-%d-%d", host, os.Getpid(), time.Now().UnixNano())
	c.mu.Unlock()
	node.AutoResumeOverride = func(db *gorm.DB) bool { return Load(db).Enabled }
	interval := c.Interval
	if interval <= 0 {
		interval = 45 * time.Second
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for range t.C {
			if !c.acquire(interval * 3) {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), interval*2)
			if _, err := c.Tick(ctx, false); err != nil {
				log.Printf("autoscale: %v", err)
			}
			cancel()
		}
	}()
}

var renewScript = redis.NewScript(`if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("pexpire", KEYS[1], ARGV[2]) else return 0 end`)

func (c *Controller) acquire(ttl time.Duration) bool {
	if c.Redis == nil {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if c.lockHeld {
		if n, err := renewScript.Run(ctx, c.Redis, []string{lockKey}, c.owner, ttl.Milliseconds()).Int(); err == nil && n == 1 {
			return true
		}
		c.lockHeld = false
	}
	ok, err := c.Redis.SetNX(ctx, lockKey, c.owner, ttl).Result()
	c.lockHeld = err == nil && ok
	return c.lockHeld
}

// Result is what one controller round saw and did.
type Result struct {
	Policy    Policy   `json:"policy"`
	Plan      Plan     `json:"plan"`
	DryRun    bool     `json:"dry_run"`
	ListError string   `json:"list_error,omitempty"`
	Done      []string `json:"done"`
}

// Tick runs one round. With dryRun it only reports the plan (it still reads
// the cloud instance list so lost instances show up).
func (c *Controller) Tick(ctx context.Context, dryRun bool) (*Result, error) {
	p := Load(c.DB)
	if !p.Enabled && !dryRun {
		return &Result{Policy: p, Done: []string{}}, nil
	}
	eval := p
	if dryRun {
		// A dry run shows what the policy would do once enabled.
		eval.Enabled = true
	}
	res, acct, acctErr := c.evaluate(ctx, eval, true)
	res.Policy = p
	res.DryRun = dryRun
	if dryRun {
		return res, nil
	}
	c.execute(ctx, p, acct, res.Plan, res)
	if acctErr != nil {
		c.setError(acctErr.Error(), false)
	}
	return res, nil
}

// Status evaluates the policy from the database only (no cloud API call).
func (c *Controller) Status(ctx context.Context) *Result {
	res, _, _ := c.evaluate(ctx, Load(c.DB), false)
	res.DryRun = true
	return res
}

func (c *Controller) evaluate(ctx context.Context, p Policy, withCloud bool) (*Result, cloudaccount.Account, error) {
	res := &Result{Policy: p, Done: []string{}}
	var acct cloudaccount.Account
	var acctErr error
	if p.AccountID == 0 {
		acctErr = fmt.Errorf("no cloud account is selected in the auto-scaling policy")
	} else if acct, acctErr = cloudaccount.Get(c.DB, p.AccountID); acctErr == nil && !acct.Ready() {
		acctErr = fmt.Errorf("credentials are missing on this account")
	}
	st, listErr := c.gather(ctx, p, acct, withCloud && acctErr == nil)
	if acctErr != nil {
		res.ListError = acctErr.Error()
	} else if listErr != nil {
		res.ListError = listErr.Error()
	}
	plan := Decide(st)
	if acctErr != nil {
		plan.ScaleUp = 0
		plan.Notes = append(plan.Notes, acctErr.Error())
	}
	res.Plan = plan
	return res, acct, acctErr
}

func (c *Controller) gather(ctx context.Context, p Policy, acct cloudaccount.Account, canList bool) (State, error) {
	now := c.now()
	st := State{Now: now, Policy: p, QueuedTasks: int(node.QueuedTaskCount(c.DB))}
	var managed []ManagedNode
	c.DB.Where("state = ?", "active").Find(&managed)
	byNode := map[uint]ManagedNode{}
	for _, m := range managed {
		byNode[m.NodeID] = m
	}
	var nodes []node.ScannerNode
	c.DB.Where("cloud_account_id <> 0 AND cloud_account_id IS NOT NULL AND archived_at IS NULL").Find(&nodes)
	ids := make([]uint, 0, len(nodes))
	for _, n := range nodes {
		ids = append(ids, n.ID)
	}
	busy := node.BusyNodeIDs(c.DB, ids)

	var listErr error
	var listRegion string
	states := map[string]string{}
	if canList {
		region := cloudnode.ResolveRegion(acct, p.Region, defaultRegion(acct))
		items, err := c.Provider.List(ctx, acct, region)
		if err != nil {
			listErr = err
		} else if len(items) < 100 {
			// The Tencent list is capped at 100; with a full page an
			// instance may be missing only because it was cut off.
			st.ListOK = true
			for _, it := range items {
				states[it.InstanceID] = it.InstanceState
			}
		}
		listRegion = region
	}
	for _, n := range nodes {
		m, isManaged := byNode[n.ID]
		v := NodeView{
			NodeID: n.ID, Name: n.Name, AccountID: n.CloudAccountID, InstanceID: n.InstanceID, Region: n.Region,
			Managed: isManaged, Status: n.Status, Busy: busy[n.ID] || n.ActiveTasks > 0, CreatedAt: n.CreatedAt,
			Disabled: n.DisabledAt != nil,
		}
		if n.LastHeartbeat != nil {
			v.LastSeen = *n.LastHeartbeat
		}
		if st.ListOK && n.InstanceID != "" && n.CloudAccountID == p.AccountID && (n.Region == "" || n.Region == listRegion) {
			if s, ok := states[n.InstanceID]; ok {
				v.CloudState = s
			} else {
				v.CloudState = "missing"
			}
		}
		if isManaged {
			if v.Busy {
				t := now
				c.DB.Model(&ManagedNode{}).Where("node_id = ?", n.ID).Update("last_busy_at", &t)
				v.IdleSince = now
			} else if m.LastBusyAt != nil {
				v.IdleSince = *m.LastBusyAt
			} else if !v.LastSeen.IsZero() {
				v.IdleSince = m.CreatedAt
			}
		}
		st.Nodes = append(st.Nodes, v)
	}
	return st, listErr
}

func defaultRegion(a cloudaccount.Account) string {
	if a.Provider == cloudaccount.ProviderAWS {
		return "us-east-1"
	}
	return "ap-guangzhou"
}

func (c *Controller) execute(ctx context.Context, p Policy, acct cloudaccount.Account, plan Plan, res *Result) {
	now := c.now()
	// Lost nodes: offline + requeue.
	if len(plan.Lost) > 0 {
		var ids []uint
		var inst []string
		var reasons []string
		for _, n := range plan.Lost {
			ids = append(ids, n.NodeID)
			inst = append(inst, n.InstanceID)
			reasons = append(reasons, n.Reason)
		}
		requeued := node.MarkNodesLost(c.DB, ids, "the cloud instance of the executing node stopped or disappeared")
		c.DB.Model(&ManagedNode{}).Where("node_id IN ?", ids).Updates(map[string]any{"state": "lost", "ended_at": &now})
		reason := strings.Join(uniq(reasons), "; ")
		if requeued > 0 {
			reason += fmt.Sprintf("; %d task(s) requeued", requeued)
		}
		c.event(Event{Action: "lost", Count: len(ids), Reason: reason, InstanceIDs: strings.Join(inst, ","), NodeIDs: joinIDs(ids)})
		res.Done = append(res.Done, fmt.Sprintf("marked %d node(s) lost, requeued %d task(s)", len(ids), requeued))
	}
	// Terminations (policy-owned only).
	if len(plan.Terminate) > 0 {
		var items []cloudnode.Instance
		var ids []uint
		var inst, reasons []string
		for _, n := range plan.Terminate {
			if !n.Managed || n.InstanceID == "" {
				continue
			}
			items = append(items, cloudnode.Instance{AccountID: acct.ID, InstanceID: n.InstanceID, Region: n.Region})
			ids = append(ids, n.NodeID)
			inst = append(inst, n.InstanceID)
			reasons = append(reasons, n.Reason)
		}
		if len(items) > 0 {
			action := "scale_down"
			for _, n := range plan.Terminate {
				if n.Status != "online" {
					action = "replace"
				}
			}
			if err := c.Provider.Terminate(ctx, acct, items); err != nil {
				c.event(Event{Action: "error", Count: len(items), Reason: "terminate: " + strings.Join(uniq(reasons), "; "), InstanceIDs: strings.Join(inst, ","), NodeIDs: joinIDs(ids), Error: err.Error()})
				c.setError(err.Error(), false)
			} else {
				requeued := node.MarkNodesLost(c.DB, ids, "the node was terminated by the auto-scaling policy")
				node.ArchiveByInstanceIDs(c.DB, inst)
				c.DB.Model(&ManagedNode{}).Where("node_id IN ?", ids).Updates(map[string]any{"state": "terminated", "ended_at": &now})
				c.event(Event{Action: action, Count: len(items), Reason: strings.Join(uniq(reasons), "; "), InstanceIDs: strings.Join(inst, ","), NodeIDs: joinIDs(ids)})
				c.setAction(fmt.Sprintf("terminated %d instance(s)", len(items)))
				if requeued > 0 {
					res.Done = append(res.Done, fmt.Sprintf("requeued %d task(s)", requeued))
				}
				res.Done = append(res.Done, fmt.Sprintf("terminated %d instance(s)", len(items)))
			}
		}
	}
	// Scale up.
	if plan.ScaleUp > 0 {
		region := cloudnode.ResolveRegion(acct, p.Region, defaultRegion(acct))
		results, err := c.Provider.Provision(ctx, acct, region, p.HostRule, plan.ScaleUp)
		var okIDs []uint
		var inst []string
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		for _, r := range results {
			if r.Error != "" {
				if errMsg == "" {
					errMsg = r.Error
				}
				continue
			}
			if r.NodeID == 0 {
				continue
			}
			okIDs = append(okIDs, r.NodeID)
			inst = append(inst, r.InstanceID)
			c.DB.Create(&ManagedNode{NodeID: r.NodeID, AccountID: acct.ID, InstanceID: r.InstanceID, Region: r.Region, State: "active"})
		}
		if len(okIDs) > 0 {
			t := now
			c.DB.Model(&Policy{}).Where("id = 1").Updates(map[string]any{"last_scale_up_at": &t})
			c.event(Event{Action: "scale_up", Count: len(okIDs), Reason: plan.ScaleUpReason, InstanceIDs: strings.Join(inst, ","), NodeIDs: joinIDs(okIDs)})
			c.setAction(fmt.Sprintf("provisioned %d %s node(s)", len(okIDs), p.HostRule))
			res.Done = append(res.Done, fmt.Sprintf("provisioned %d node(s)", len(okIDs)))
		}
		if errMsg != "" {
			c.event(Event{Action: "error", Count: plan.ScaleUp - len(okIDs), Reason: "scale up: " + plan.ScaleUpReason, Error: errMsg})
			c.setError(errMsg, true)
			res.Done = append(res.Done, "scale up failed: "+errMsg)
		} else if len(okIDs) > 0 {
			c.DB.Model(&Policy{}).Where("id = 1").Updates(map[string]any{"fail_count": 0, "next_attempt_at": nil, "last_error": ""})
		}
	}
}

func (c *Controller) setAction(msg string) {
	t := c.now()
	c.DB.Model(&Policy{}).Where("id = 1").Updates(map[string]any{"last_action": msg, "last_action_at": &t})
}

// setError records the last error; when backoff is set the next scale-up is
// delayed exponentially (longer for billing or credential errors).
func (c *Controller) setError(msg string, backoff bool) {
	now := c.now()
	updates := map[string]any{"last_error": msg, "last_error_at": &now}
	if backoff {
		p := Load(c.DB)
		fails := p.FailCount + 1
		next := now.Add(Backoff(fails, time.Duration(p.ScaleUpCooldownMin)*time.Minute, msg))
		updates["fail_count"] = fails
		updates["next_attempt_at"] = &next
	}
	c.DB.Model(&Policy{}).Where("id = 1").Updates(updates)
}

func (c *Controller) event(e Event) {
	if err := c.DB.Create(&e).Error; err != nil {
		log.Printf("autoscale: failed to record event: %v", err)
		return
	}
	var cutoff Event
	if c.DB.Order("id DESC").Offset(500).Limit(1).Find(&cutoff); cutoff.ID > 0 {
		c.DB.Where("id <= ?", cutoff.ID).Delete(&Event{})
	}
}

// RecordPolicyChange writes an audit event for a saved policy.
func (c *Controller) RecordPolicyChange(before, after Policy) {
	if before.Enabled == after.Enabled && before.MinNodes == after.MinNodes && before.MaxNodes == after.MaxNodes &&
		before.MaxInstances == after.MaxInstances && before.HostRule == after.HostRule && before.AccountID == after.AccountID &&
		before.Region == after.Region && before.ScaleDownEnabled == after.ScaleDownEnabled && before.IdleTimeoutMin == after.IdleTimeoutMin &&
		before.ScaleUpCooldownMin == after.ScaleUpCooldownMin && before.ScheduleStart == after.ScheduleStart && before.ScheduleEnd == after.ScheduleEnd {
		return
	}
	state := "disabled"
	if after.Enabled {
		state = "enabled"
	}
	rule := after.HostRule
	if rule == "" {
		rule = "-"
	}
	c.event(Event{Action: "policy", Reason: fmt.Sprintf("policy %s: min %d, max %d, cap %d, rule %s", state, after.MinNodes, after.MaxNodes, after.MaxInstances, rule)})
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func joinIDs(ids []uint) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("%d", id)
	}
	return strings.Join(parts, ",")
}
