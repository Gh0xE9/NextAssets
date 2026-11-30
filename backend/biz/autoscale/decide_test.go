package autoscale

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

func pol() Policy {
	p := DefaultPolicy()
	p.Enabled = true
	p.AccountID = 7
	p.HostRule = "2C2G"
	p.MinNodes, p.MaxNodes, p.MaxInstances = 2, 3, 3
	return p
}

func online(id uint, managed, busy bool) NodeView {
	return NodeView{NodeID: id, AccountID: 7, InstanceID: "ins-" + string(rune('a'+id)), Managed: managed, Status: "online", Busy: busy,
		CreatedAt: t0.Add(-time.Hour), LastSeen: t0, IdleSince: t0.Add(-time.Hour), CloudState: "RUNNING"}
}

func TestDecideScaleUpToMin(t *testing.T) {
	plan := Decide(State{Now: t0, Policy: pol(), ListOK: true})
	if plan.ScaleUp != 2 || plan.Desired != 2 {
		t.Fatalf("want +2, got %+v", plan)
	}
	plan = Decide(State{Now: t0, Policy: pol(), ListOK: true, Nodes: []NodeView{online(1, false, false)}})
	if plan.ScaleUp != 1 {
		t.Fatalf("want +1 with one manual node online, got %d", plan.ScaleUp)
	}
}

func TestDecideCountsBootingNodes(t *testing.T) {
	booting := NodeView{NodeID: 2, AccountID: 7, InstanceID: "ins-b", Managed: true, Status: "unknown", CreatedAt: t0.Add(-2 * time.Minute)}
	plan := Decide(State{Now: t0, Policy: pol(), ListOK: true, Nodes: []NodeView{online(1, true, false), booting}})
	if plan.ScaleUp != 0 || plan.Booting != 1 {
		t.Fatalf("booting node must count toward min, got %+v", plan)
	}
}

func TestDecideRespectsCapCooldownBackoff(t *testing.T) {
	p := pol()
	p.MinNodes, p.MaxNodes, p.MaxInstances = 3, 3, 3
	// Two managed nodes that are offline but recently seen still hold the cap.
	off := func(id uint) NodeView {
		n := online(id, true, false)
		n.Status = "offline"
		n.LastSeen = t0.Add(-time.Minute)
		return n
	}
	plan := Decide(State{Now: t0, Policy: p, ListOK: true, Nodes: []NodeView{off(1), off(2)}})
	if plan.ScaleUp != 1 {
		t.Fatalf("cap 3 with 2 owned instances allows +1, got %d", plan.ScaleUp)
	}
	last := t0.Add(-2 * time.Minute)
	p.LastScaleUpAt = &last
	if plan = Decide(State{Now: t0, Policy: p, ListOK: true}); plan.ScaleUp != 0 {
		t.Fatalf("cooldown must block scale up, got %d", plan.ScaleUp)
	}
	p.LastScaleUpAt = nil
	next := t0.Add(10 * time.Minute)
	p.NextAttemptAt, p.FailCount = &next, 2
	if plan = Decide(State{Now: t0, Policy: p, ListOK: true}); plan.ScaleUp != 0 {
		t.Fatalf("backoff must block scale up, got %d", plan.ScaleUp)
	}
}

func TestDecideLostInstances(t *testing.T) {
	gone := online(1, true, true)
	gone.CloudState = "missing"
	stopped := online(2, true, false)
	stopped.CloudState = "STOPPED"
	manual := online(3, false, true)
	manual.CloudState = "missing"
	fresh := online(4, true, false)
	fresh.CloudState = "missing"
	fresh.CreatedAt = t0.Add(-time.Minute)
	manualStopped := online(5, false, true)
	manualStopped.CloudState = "STOPPED"
	plan := Decide(State{Now: t0, Policy: pol(), ListOK: true, Nodes: []NodeView{gone, stopped, manual, fresh, manualStopped}})
	if len(plan.Lost) != 3 {
		t.Fatalf("want 3 lost (fresh instance and missing manual node left to the heartbeat), got %+v", plan.Lost)
	}
	for _, l := range plan.Lost {
		if l.NodeID == 3 || l.NodeID == 4 {
			t.Fatalf("node %d must not be declared lost", l.NodeID)
		}
	}
	if len(plan.Terminate) != 1 || plan.Terminate[0].NodeID != 2 {
		t.Fatalf("only the stopped policy instance should be terminated, got %+v", plan.Terminate)
	}
	if plan.Online != 2 || plan.ScaleUp != 0 {
		t.Fatalf("the fresh and the manual node remain online (min 2), got online=%d up=%d", plan.Online, plan.ScaleUp)
	}
	// Without a cloud list nothing is declared lost.
	if plan = Decide(State{Now: t0, Policy: pol(), ListOK: false, Nodes: []NodeView{gone}}); len(plan.Lost) != 0 {
		t.Fatal("must not declare nodes lost without a cloud list")
	}
}

func TestDecideReplacesUnhealthyPolicyNodes(t *testing.T) {
	never := NodeView{NodeID: 1, AccountID: 7, InstanceID: "ins-a", Managed: true, Status: "unknown", CreatedAt: t0.Add(-20 * time.Minute), CloudState: "RUNNING"}
	dead := online(2, true, false)
	dead.Status, dead.LastSeen = "offline", t0.Add(-11*time.Minute)
	manualDead := online(3, false, false)
	manualDead.Status, manualDead.LastSeen = "offline", t0.Add(-11*time.Minute)
	plan := Decide(State{Now: t0, Policy: pol(), ListOK: true, Nodes: []NodeView{never, dead, manualDead}})
	if len(plan.Terminate) != 2 {
		t.Fatalf("want 2 policy nodes replaced, got %+v", plan.Terminate)
	}
	if plan.ScaleUp != 2 {
		t.Fatalf("want +2 replacements, got %d", plan.ScaleUp)
	}
}

func TestDecideScaleDown(t *testing.T) {
	p := pol()
	p.MinNodes, p.MaxNodes = 1, 2
	nodes := []NodeView{online(1, false, false), online(2, true, true), online(3, true, false), online(4, true, false)}
	nodes[3].CreatedAt = t0.Add(-10 * time.Minute)
	plan := Decide(State{Now: t0, Policy: p, ListOK: true, Nodes: nodes})
	if len(plan.Terminate) != 2 {
		t.Fatalf("4 online > max 2: terminate the 2 idle policy nodes, got %+v", plan.Terminate)
	}
	if plan.Terminate[0].NodeID != 4 {
		t.Fatalf("newest idle node goes first, got %d", plan.Terminate[0].NodeID)
	}
	// Busy and manual nodes are never terminated.
	plan = Decide(State{Now: t0, Policy: p, ListOK: true, Nodes: []NodeView{online(1, false, false), online(2, true, true), online(3, false, false)}})
	if len(plan.Terminate) != 0 {
		t.Fatalf("must not terminate busy or manual nodes, got %+v", plan.Terminate)
	}
}

func TestDecideIdleTimeout(t *testing.T) {
	p := pol()
	p.MinNodes, p.MaxNodes, p.ScaleDownEnabled, p.IdleTimeoutMin = 1, 3, true, 30
	nodes := []NodeView{online(1, true, false), online(2, true, false)}
	nodes[1].IdleSince = t0.Add(-5 * time.Minute)
	plan := Decide(State{Now: t0, Policy: p, ListOK: true, Nodes: nodes})
	if len(plan.Terminate) != 1 || plan.Terminate[0].NodeID != 1 {
		t.Fatalf("node idle for an hour goes, got %+v", plan.Terminate)
	}
	if plan = Decide(State{Now: t0, Policy: p, ListOK: true, Nodes: nodes, QueuedTasks: 2}); len(plan.Terminate) != 0 {
		t.Fatal("must not scale down while tasks are queued")
	}
	p.ScaleDownEnabled = false
	if plan = Decide(State{Now: t0, Policy: p, ListOK: true, Nodes: nodes}); len(plan.Terminate) != 0 {
		t.Fatal("idle scale-down needs the toggle")
	}
	// Never below min.
	p.ScaleDownEnabled = true
	if plan = Decide(State{Now: t0, Policy: p, ListOK: true, Nodes: nodes[:1]}); len(plan.Terminate) != 0 {
		t.Fatal("must keep min nodes")
	}
}

func TestDecideQueuedDemandAndWindow(t *testing.T) {
	p := pol()
	p.MinNodes = 0
	if plan := Decide(State{Now: t0, Policy: p, ListOK: true}); plan.ScaleUp != 0 {
		t.Fatal("min 0 and no work: nothing to do")
	}
	if plan := Decide(State{Now: t0, Policy: p, ListOK: true, QueuedTasks: 3}); plan.ScaleUp != 1 {
		t.Fatalf("queued work with no node: want +1, got %d", plan.ScaleUp)
	}
	p.MinNodes = 2
	p.ScheduleStart, p.ScheduleEnd = "22:00", "06:00"
	if plan := Decide(State{Now: t0, Policy: p, ListOK: true}); plan.ScaleUp != 0 || plan.InWindow {
		t.Fatalf("12:00 is outside 22:00-06:00, got %+v", plan)
	}
	if plan := Decide(State{Now: t0.Add(11 * time.Hour), Policy: p, ListOK: true}); plan.ScaleUp != 2 {
		t.Fatalf("23:00 is inside the wrapped window, got %d", plan.ScaleUp)
	}
}

func TestDecideDisabled(t *testing.T) {
	p := pol()
	p.Enabled = false
	plan := Decide(State{Now: t0, Policy: p, ListOK: true})
	if plan.ScaleUp != 0 || len(plan.Terminate) != 0 {
		t.Fatalf("disabled policy must not act, got %+v", plan)
	}
}

func TestBackoff(t *testing.T) {
	if d := Backoff(1, 5*time.Minute, "timeout"); d != 5*time.Minute {
		t.Fatalf("first failure waits the cooldown, got %s", d)
	}
	if d := Backoff(3, 5*time.Minute, "timeout"); d != 20*time.Minute {
		t.Fatalf("doubles, got %s", d)
	}
	if d := Backoff(1, 5*time.Minute, "Cloud API call failed: InsufficientBalance"); d != 30*time.Minute {
		t.Fatalf("billing errors start at 30m, got %s", d)
	}
	if d := Backoff(20, 5*time.Minute, "InsufficientBalance"); d != MaxBackoff {
		t.Fatalf("capped, got %s", d)
	}
}
