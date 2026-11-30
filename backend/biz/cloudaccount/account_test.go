package cloudaccount

import (
	"os"
	"strings"
	"testing"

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
	if err := db.AutoMigrate(&Account{}, &node.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestCreatePublicAndEncryption(t *testing.T) {
	db := testDB(t)
	a, err := Create(db, Input{
		Provider: ProviderTencent, Name: "Prod CN",
		SecretID: "AKIDtestsecretid0001", SecretKey: "tencent-secret-value",
		Region: "ap-guangzhou", InstanceType: "S5.MEDIUM4",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(a.SecretID, "enc:v1:") || !strings.HasPrefix(a.SecretKey, "enc:v1:") {
		t.Fatalf("secrets should be encrypted at rest, got %q / %q", a.SecretID, a.SecretKey)
	}
	if strings.Contains(a.SecretID, "AKIDtestsecretid0001") || strings.Contains(a.SecretKey, "tencent-secret-value") {
		t.Fatal("plaintext secret stored in the database")
	}
	pub := a.Public()
	if pub.SecretID == "AKIDtestsecretid0001" || !pub.HasSecretKey || !pub.Configured {
		t.Fatalf("public view leaked or missed secrets: %+v", pub)
	}
	if !strings.Contains(pub.SecretID, "********") {
		t.Fatalf("secret id should be masked: %q", pub.SecretID)
	}
	id, key := a.Secrets()
	if id != "AKIDtestsecretid0001" || key != "tencent-secret-value" {
		t.Fatalf("decrypt mismatch: %q %q", id, key)
	}
}

func TestUpdateOneAccountDoesNotTouchAnother(t *testing.T) {
	db := testDB(t)
	a, err := Create(db, Input{Provider: ProviderTencent, Name: "A", SecretID: "AKIDaaaaaaaaaaaaaa", SecretKey: "key-a"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Create(db, Input{Provider: ProviderAWS, Name: "B", SecretID: "AKIATESTONLY00000000", SecretKey: "key-b", Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Update(db, a.ID, Input{Name: "A-renamed", SecretID: "********", SecretKey: "", Region: "ap-shanghai"})
	if err != nil {
		t.Fatal(err)
	}
	gotA, _ := Get(db, a.ID)
	gotB, _ := Get(db, b.ID)
	idA, keyA := gotA.Secrets()
	idB, keyB := gotB.Secrets()
	if gotA.Name != "A-renamed" || gotA.Region != "ap-shanghai" {
		t.Fatalf("account A not updated: %+v", gotA)
	}
	if idA != "AKIDaaaaaaaaaaaaaa" || keyA != "key-a" {
		t.Fatalf("account A secrets changed unexpectedly: %q %q", idA, keyA)
	}
	if gotB.Name != "B" || idB != "AKIATESTONLY00000000" || keyB != "key-b" {
		t.Fatalf("account B was modified: name=%q id=%q key=%q", gotB.Name, idB, keyB)
	}
}

func TestDuplicateNamePerProvider(t *testing.T) {
	db := testDB(t)
	if _, err := Create(db, Input{Provider: ProviderTencent, Name: "Shared", SecretID: "AKIDaaaaaaaaaaaaaa", SecretKey: "k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(db, Input{Provider: ProviderTencent, Name: "Shared", SecretID: "AKIDbbbbbbbbbbbbbb", SecretKey: "k2"}); err == nil {
		t.Fatal("expected duplicate name to fail")
	}
	if _, err := Create(db, Input{Provider: ProviderAWS, Name: "Shared", SecretID: "AKIATESTONLY00000000", SecretKey: "k3", Region: "us-west-2"}); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateLegacy(t *testing.T) {
	db := testDB(t)
	if err := node.SaveSettings(db, map[string]string{
		"cloud.secret_id":       "AKIDlegacytencent000",
		"cloud.secret_key":      "legacy-tencent-key",
		"cloud.region":          "ap-tokyo",
		"aws.access_key_id":     "AKIATESTONLY00000000",
		"aws.secret_access_key": "legacy-aws-key",
		"aws.regions":           "us-west-2,ap-northeast-1",
		"aws.endpoint":          "http://127.0.0.1:4566",
	}); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacy(db); err != nil {
		t.Fatal(err)
	}
	rows, err := List(db, "")
	if err != nil || len(rows) != 2 {
		t.Fatalf("expected 2 migrated accounts, got %d %v", len(rows), err)
	}
	if err := MigrateLegacy(db); err != nil {
		t.Fatal(err)
	}
	rows, _ = List(db, "")
	if len(rows) != 2 {
		t.Fatalf("migration should be idempotent, got %d", len(rows))
	}
	var awsAcct Account
	for _, r := range rows {
		if r.Provider == ProviderAWS {
			awsAcct = r
		}
	}
	cfg, err := AWSConfig(awsAcct)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AccessKeyID != "AKIATESTONLY00000000" || cfg.SecretAccessKey != "legacy-aws-key" || cfg.Endpoint != "http://127.0.0.1:4566" {
		t.Fatalf("aws config: %+v", cfg)
	}
	if strings.Join(cfg.Regions, ",") != "us-west-2,ap-northeast-1" {
		t.Fatalf("regions: %v", cfg.Regions)
	}
}

func TestGetManyMissing(t *testing.T) {
	db := testDB(t)
	a, err := Create(db, Input{Provider: ProviderTencent, Name: "Only", SecretID: "AKIDaaaaaaaaaaaaaa", SecretKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := GetMany(db, []uint{a.ID, a.ID + 9}); err == nil || !strings.Contains(err.Error(), "was not found") {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestMain(m *testing.M) {
	os.Setenv("NEXTASSETS_SECRET_KEY", "test-secret-key-do-not-use-elsewhere")
	os.Exit(m.Run())
}
