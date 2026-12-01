package vulnlink

import (
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
)

func TestStoreDedupesAndDropsFalsePositives(t *testing.T) {
	db := testDB(t)
	a := model.Asset{IP: "192.168.0.107", Hash: AssetHash("192.168.0.107", 80), Context: `{"port":80,"service":"http","banner":""}`}
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&assetTaskRow{AssetID: a.ID, TaskID: 9})

	fp := model.Vuln{Name: "neo4j 弱口令", Description: "Weak credentials found on 192.168.0.107:80: username neo4j, password 1****6", Risk: "高"}
	res, err := Store(db, fp, 9)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Dropped {
		t.Fatalf("neo4j on generic http :80 must be dropped, got %+v", res)
	}

	sshAsset := model.Asset{IP: "172.21.0.7", Hash: AssetHash("172.21.0.7", 22), Context: `{"port":22,"service":"ssh","banner":"OpenSSH"}`}
	if err := db.Create(&sshAsset).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&assetTaskRow{AssetID: sshAsset.ID, TaskID: 10})
	ok := model.Vuln{Name: "SSH 爆破", Description: "Weak credentials found on 172.21.0.7:22: username root, password ****", Risk: "高"}
	first, err := Store(db, ok, 10)
	if err != nil || first.Dropped || !first.Created || first.Linked != 1 {
		t.Fatalf("ssh finding should be stored and linked: %+v %v", first, err)
	}
	second, err := Store(db, ok, 11)
	if err != nil || second.Dropped || second.Created {
		t.Fatalf("same finding must be merged, not created again: %+v %v", second, err)
	}
	if second.Vuln.ID != first.Vuln.ID {
		t.Fatalf("dedupe ids %d vs %d", second.Vuln.ID, first.Vuln.ID)
	}
	var n int64
	db.Model(&model.Vuln{}).Count(&n)
	if n != 1 {
		t.Fatalf("want 1 vuln row, got %d", n)
	}
}

func TestCleanupRemovesDuplicateHTTPFalsePositives(t *testing.T) {
	db := testDB(t)
	a := model.Asset{IP: "192.168.0.107", Hash: AssetHash("192.168.0.107", 80), Context: `{"port":80,"service":"http"}`}
	db.Create(&a)
	var rows []model.Vuln
	for i := 0; i < 3; i++ {
		v := model.Vuln{Name: "未授权访问：guest默认密码", Description: "Target 192.168.0.107:80 (rabbitmq) matched vulnerability: 未授权访问：guest默认密码", Risk: "高"}
		db.Create(&v)
		db.Create(&model.VulnAssets{VulnID: v.ID, AssetsID: a.ID})
		rows = append(rows, v)
	}
	res, err := CleanupNoisy(db)
	if err != nil {
		t.Fatal(err)
	}
	if res.Dropped+res.Merged < 3 {
		t.Fatalf("expected the three rabbitmq-on-http rows to be cleaned, got %+v", res)
	}
	var left int64
	db.Model(&model.Vuln{}).Count(&left)
	if left != 0 {
		t.Fatalf("want 0 remaining noisy rows, got %d (cleanup=%+v)", left, res)
	}
	var links int64
	db.Model(&model.VulnAssets{}).Count(&links)
	if links != 0 {
		t.Fatalf("want no leftover links, got %d", links)
	}
}
