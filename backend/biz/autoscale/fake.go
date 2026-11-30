package autoscale

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudnode"
)

// FakeCloud is an in-memory cloud used by unit tests and by the local test
// mode (NEXTASSETS_AUTOSCALE_FAKE=1). It never calls a real provider.
type FakeCloud struct {
	mu        sync.Mutex
	seq       int
	Instances map[string]*cloudnode.Instance
	// ProvisionErr, when set, makes every Provision fail with it.
	ProvisionErr error
	Provisions   int
	Terminated   []string
}

func NewFakeCloud() *FakeCloud { return &FakeCloud{Instances: map[string]*cloudnode.Instance{}} }

var (
	sharedFake     *FakeCloud
	sharedFakeOnce sync.Once
)

// TestModeEnabled reports whether NEXTASSETS_AUTOSCALE_FAKE=1 is set.
func TestModeEnabled() bool { return os.Getenv("NEXTASSETS_AUTOSCALE_FAKE") == "1" }

// SharedFakeCloud is the process-wide fake cloud used in test mode, so the
// cloud pages and the controller see the same simulated instances.
func SharedFakeCloud() *FakeCloud {
	sharedFakeOnce.Do(func() { sharedFake = NewFakeCloud() })
	return sharedFake
}

// Factory returns a cloudnode.DriverFactory backed by this fake cloud, so the
// real cloudnode.Dispatch path (node record, token, user data) is exercised.
func (f *FakeCloud) Factory() cloudnode.DriverFactory {
	return func(a cloudaccount.Account, region string) (cloudnode.Driver, error) {
		return &fakeDriver{cloud: f, region: region}, nil
	}
}

// SetState changes an instance state, or removes it with "missing".
func (f *FakeCloud) SetState(id, state string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if state == "missing" {
		delete(f.Instances, id)
		return
	}
	if it, ok := f.Instances[id]; ok {
		it.InstanceState = state
	}
}

type fakeDriver struct {
	cloud  *FakeCloud
	region string
}

func (d *fakeDriver) Provision(_ context.Context, spec cloudnode.Spec) (string, error) {
	f := d.cloud
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Provisions++
	if f.ProvisionErr != nil {
		return "", f.ProvisionErr
	}
	f.seq++
	id := fmt.Sprintf("ins-fake%04d", f.seq)
	f.Instances[id] = &cloudnode.Instance{InstanceID: id, InstanceName: spec.Name, InstanceType: spec.InstanceType, InstanceState: "RUNNING",
		Region: d.region, CreatedTime: time.Now().UTC().Format(time.RFC3339)}
	return id, nil
}

func (d *fakeDriver) Terminate(_ context.Context, ids []string) error {
	f := d.cloud
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		delete(f.Instances, id)
		f.Terminated = append(f.Terminated, id)
	}
	return nil
}

func (d *fakeDriver) List(context.Context) ([]cloudnode.Instance, error) {
	f := d.cloud
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]cloudnode.Instance, 0, len(f.Instances))
	for _, it := range f.Instances {
		out = append(out, *it)
	}
	return out, nil
}

func (d *fakeDriver) ListHostRules(context.Context) ([]cloudnode.HostRule, error) {
	return []cloudnode.HostRule{
		{Region: d.region, Rule: "2C2G", CPU: 2, MemoryGiB: 2, InstanceType: "FAKE.SMALL"},
		{Region: d.region, Rule: "2C4G", CPU: 2, MemoryGiB: 4, InstanceType: "FAKE.MEDIUM"},
	}, nil
}

func (d *fakeDriver) ResolveLaunch(_ context.Context, rule string, hints cloudnode.Spec) (cloudnode.Spec, error) {
	if !strings.EqualFold(rule, "2C2G") && !strings.EqualFold(rule, "2C4G") {
		return cloudnode.Spec{}, fmt.Errorf("no sellable instance type matches %s", rule)
	}
	return cloudnode.Spec{InstanceType: "FAKE." + strings.ToUpper(rule), ImageID: "img-fake", HostRule: rule}, nil
}
