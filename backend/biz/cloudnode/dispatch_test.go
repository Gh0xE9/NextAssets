package cloudnode

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	t.Setenv("NEXTASSETS_SECRET_KEY", "test-secret-key-do-not-use-elsewhere")
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&cloudaccount.Account{}, &node.SystemSetting{}, &node.ScannerNode{}); err != nil {
		t.Fatal(err)
	}
	return db
}

type fakeDriver struct {
	id          string
	err         error
	list        []Instance
	listErr     error
	provisioned []Spec
	terminated  []string
}

func (f *fakeDriver) Provision(_ context.Context, spec Spec) (string, error) {
	f.provisioned = append(f.provisioned, spec)
	return f.id, f.err
}

func (f *fakeDriver) Terminate(_ context.Context, ids []string) error {
	f.terminated = append(f.terminated, ids...)
	return f.err
}

func (f *fakeDriver) List(context.Context) ([]Instance, error) {
	return f.list, f.listErr
}

func mustAcct(t *testing.T, db *gorm.DB, provider, name string) cloudaccount.Account {
	t.Helper()
	sid := "AKIDaaaaaaaaaaaaaa"
	if provider == cloudaccount.ProviderAWS {
		sid = "AKIATESTONLY00000000"
	}
	a, err := cloudaccount.Create(db, cloudaccount.Input{
		Provider: provider, Name: name, SecretID: sid, SecretKey: "secret-for-" + name,
		Region: "ap-guangzhou", InstanceType: "S5.MEDIUM4", ImageID: "img-l8ogq96v",
	})
	if err != nil {
		if provider == cloudaccount.ProviderAWS {
			a, err = cloudaccount.Create(db, cloudaccount.Input{
				Provider: provider, Name: name, SecretID: sid, SecretKey: "secret-for-" + name,
				Region: "us-east-1", InstanceType: "t3.medium", ImageID: "ami-1234567890ab",
			})
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestDispatchSkipsFailedAccount(t *testing.T) {
	db := testDB(t)
	tencent := mustAcct(t, db, cloudaccount.ProviderTencent, "Tencent Prod")
	aws := mustAcct(t, db, cloudaccount.ProviderAWS, "AWS Lab")
	ok := &fakeDriver{id: "ins-ok"}
	fail := &fakeDriver{id: "", err: errors.New("Code=FailedOperation, message=quota")}
	opt := Options{
		Count: 1,
		NewDriver: func(a cloudaccount.Account, region string) (Driver, error) {
			if a.ID == aws.ID {
				return fail, nil
			}
			return ok, nil
		},
		UserData: func(nodeID, token string) (string, error) {
			return "userdata-" + nodeID, nil
		},
	}
	got := Dispatch(context.Background(), db, []cloudaccount.Account{tencent, aws}, opt)
	if len(got) != 2 {
		t.Fatalf("results: %+v", got)
	}
	var okN, failN int
	for _, r := range got {
		if r.Error == "" {
			okN++
			if r.AccountID != tencent.ID || r.InstanceID != "ins-ok" || r.NodeID == 0 {
				t.Fatalf("successful result: %+v", r)
			}
		} else {
			failN++
			if r.AccountID != aws.ID || r.NodeID != 0 || !strings.Contains(r.Error, "FailedOperation") {
				t.Fatalf("failed result: %+v", r)
			}
		}
	}
	if okN != 1 || failN != 1 {
		t.Fatalf("ok=%d fail=%d results=%+v", okN, failN, got)
	}
	var nodes []node.ScannerNode
	db.Find(&nodes)
	if len(nodes) != 1 || nodes[0].CloudAccountID != tencent.ID || nodes[0].InstanceID != "ins-ok" {
		t.Fatalf("nodes after mixed dispatch: %+v", nodes)
	}
	still, _ := cloudaccount.Get(db, aws.ID)
	if !still.Ready() || still.Name != "AWS Lab" {
		t.Fatalf("failed account was modified: %+v", still)
	}
	if len(ok.provisioned) != 1 || ok.provisioned[0].UserData != fmt.Sprintf("userdata-%d", nodes[0].ID) {
		t.Fatalf("tencent driver calls: %+v", ok.provisioned)
	}
	if len(fail.provisioned) != 1 {
		t.Fatalf("aws driver should still be called once, got %d", len(fail.provisioned))
	}
}

func TestListIsolatesAccountErrors(t *testing.T) {
	db := testDB(t)
	a := mustAcct(t, db, cloudaccount.ProviderTencent, "OK")
	b := mustAcct(t, db, cloudaccount.ProviderAWS, "Bad")
	ok := &fakeDriver{list: []Instance{{InstanceID: "ins-1", InstanceName: "nextassets-scanner", InstanceState: "RUNNING"}}}
	bad := &fakeDriver{listErr: errors.New("Code=AuthFailure.SecretIdNotFound")}
	items, errs := ListInstances(context.Background(), []cloudaccount.Account{a, b}, Options{
		NewDriver: func(acct cloudaccount.Account, region string) (Driver, error) {
			if acct.ID == b.ID {
				return bad, nil
			}
			return ok, nil
		},
	})
	if len(items) != 1 || items[0].AccountID != a.ID || items[0].AccountName != "OK" {
		t.Fatalf("items: %+v", items)
	}
	if len(errs) != 1 || errs[0].AccountID != b.ID || !strings.Contains(errs[0].Error, "AuthFailure.SecretIdNotFound") {
		t.Fatalf("errors: %+v", errs)
	}
}

func TestTerminateGroupsByAccount(t *testing.T) {
	db := testDB(t)
	a := mustAcct(t, db, cloudaccount.ProviderTencent, "A")
	b := mustAcct(t, db, cloudaccount.ProviderAWS, "B")
	da, dbdrv := &fakeDriver{}, &fakeDriver{}
	errs := Terminate(context.Background(), map[uint]cloudaccount.Account{a.ID: a, b.ID: b}, []Instance{
		{AccountID: a.ID, InstanceID: "ins-a1", Region: "ap-guangzhou"},
		{AccountID: a.ID, InstanceID: "ins-a2", Region: "ap-guangzhou"},
		{AccountID: b.ID, InstanceID: "i-b", Region: "us-east-1"},
	}, Options{NewDriver: func(acct cloudaccount.Account, region string) (Driver, error) {
		if acct.ID == b.ID {
			return dbdrv, nil
		}
		return da, nil
	}})
	if len(errs) != 0 {
		t.Fatalf("errs: %+v", errs)
	}
	if strings.Join(da.terminated, ",") != "ins-a1,ins-a2" {
		t.Fatalf("tencent terminated: %v", da.terminated)
	}
	if strings.Join(dbdrv.terminated, ",") != "i-b" {
		t.Fatalf("aws terminated: %v", dbdrv.terminated)
	}
}
