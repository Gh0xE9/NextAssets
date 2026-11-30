package cloudaws

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"gorm.io/gorm"
)

// Setting keys.
const (
	KeyAccessKeyID     = "aws.access_key_id"
	KeySecretAccessKey = "aws.secret_access_key"
	KeyRegions         = "aws.regions"
	KeyEndpoint        = "aws.endpoint"
	KeyIncludePrivate  = "aws.include_private"
)

// ConfigFromSettings reads the AWS settings (secrets are decrypted by
// node.GetSetting).
func ConfigFromSettings(db *gorm.DB) (Config, error) {
	c := Config{
		AccessKeyID:     node.GetSetting(db, KeyAccessKeyID),
		SecretAccessKey: node.GetSetting(db, KeySecretAccessKey),
		Endpoint:        node.GetSetting(db, KeyEndpoint),
	}
	if c.AccessKeyID == "" || c.SecretAccessKey == "" {
		return c, fmt.Errorf("AWS credentials are missing; set aws.access_key_id / aws.secret_access_key in System Settings")
	}
	rs, err := ParseRegions(node.GetSetting(db, KeyRegions))
	if err != nil {
		return c, err
	}
	if len(rs) == 0 {
		rs = []string{"us-east-1"}
	}
	c.Regions = rs
	return c, nil
}

// RegionResult is the per-region outcome of a sync.
type RegionResult struct {
	Region    string `json:"region"`
	Instances int    `json:"instances"`
	EIPs      int    `json:"eips"`
	Error     string `json:"error,omitempty"`
}

// Result summarizes a sync run.
type Result struct {
	Regions []RegionResult `json:"regions"`
	Found   int            `json:"found"`
	Created int            `json:"created"`
	Updated int            `json:"updated"`
}

// Sync collects resources from every region and upserts them into assets.
// Asset hashes use the same ip|domain key as scan results, so a later scan
// of the same address enriches the same asset.
func Sync(ctx context.Context, db *gorm.DB, newClient ClientFactory, regions []string, includePrivate bool, projectID *uint) (Result, error) {
	var res Result
	for _, region := range regions {
		rr := RegionResult{Region: region}
		items, err := CollectRegion(ctx, newClient(region), region, includePrivate)
		if err != nil {
			rr.Error = err.Error()
			log.Printf("AWS sync: region %s failed: %v", region, err)
			res.Regions = append(res.Regions, rr)
			continue
		}
		for _, it := range items {
			if it.Kind == "eip" {
				rr.EIPs++
			} else {
				rr.Instances++
			}
			created, err := upsert(db, it, projectID)
			if err != nil {
				log.Printf("AWS sync: failed to store %s (%s): %v", it.IP, it.Region, err)
				continue
			}
			if created {
				res.Created++
			} else {
				res.Updated++
			}
		}
		res.Found += len(items)
		res.Regions = append(res.Regions, rr)
	}
	ok := false
	for _, r := range res.Regions {
		if r.Error == "" {
			ok = true
		}
	}
	if !ok && len(res.Regions) > 0 {
		return res, fmt.Errorf("AWS sync failed in every region: %s", res.Regions[0].Error)
	}
	node.InvalidateDashboardCache()
	log.Printf("AWS sync finished: %d found, %d created, %d updated", res.Found, res.Created, res.Updated)
	return res, nil
}

func tagsFor(r Resource) string {
	t := []string{"aws", r.Kind, r.Region}
	if r.Private {
		t = append(t, "private")
	}
	return strings.Join(t, ",")
}

func mergeTags(a, b string) string {
	seen := map[string]bool{}
	var out []string
	for _, p := range strings.Split(a+","+b, ",") {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	j := strings.Join(out, ",")
	if len(j) > 255 {
		j = j[:255]
	}
	return j
}

func contextFor(r Resource) string {
	b, _ := json.Marshal(map[string]any{"title": r.Title(), "source": "aws", "aws": r, "synced_at": time.Now().UTC().Format(time.RFC3339)})
	return string(b)
}

func upsert(db *gorm.DB, r Resource, projectID *uint) (bool, error) {
	hash := fmt.Sprintf("%x", md5.Sum([]byte(r.IP+"|")))
	status := int8(0)
	if r.Running() {
		status = 1
	}
	var existing model.Asset
	err := db.Where("hash = ?", hash).First(&existing).Error
	created := false
	if err == nil {
		upd := map[string]any{"tags": mergeTags(existing.Tags, tagsFor(r)), "status": status}
		ctxMap := map[string]any{}
		if existing.Context == "" || json.Unmarshal([]byte(existing.Context), &ctxMap) != nil {
			upd["context"] = contextFor(r)
		} else {
			// keep scan results; only refresh the aws block
			ctxMap["aws"] = r
			if _, ok := ctxMap["title"]; !ok {
				ctxMap["title"] = r.Title()
			}
			b, _ := json.Marshal(ctxMap)
			upd["context"] = string(b)
		}
		if err := db.Model(&model.Asset{}).Where("id = ?", existing.ID).Updates(upd).Error; err != nil {
			return false, err
		}
	} else if err == gorm.ErrRecordNotFound {
		existing = model.Asset{IP: r.IP, Hash: hash, Tags: tagsFor(r), Status: status, Context: contextFor(r)}
		if err := db.Create(&existing).Error; err != nil {
			return false, err
		}
		created = true
	} else {
		return false, err
	}
	if projectID != nil {
		var n int64
		db.Model(&node.AssetTask{}).Where("asset_id = ? AND project_id = ?", existing.ID, *projectID).Count(&n)
		if n == 0 {
			db.Create(&node.AssetTask{AssetID: existing.ID, TaskID: 0, ProjectID: projectID})
		}
	}
	return created, nil
}
