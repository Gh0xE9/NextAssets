package vulnlink

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"gorm.io/gorm"
)

// StoreResult is the outcome of inserting or merging one finding.
type StoreResult struct {
	Vuln    model.Vuln
	Created bool
	Linked  int
	Dropped bool
}

// Store validates a finding, reuses an existing row when the same
// asset+port+type+evidence has already been recorded, and links it to
// matching assets and the reporting task.
func Store(db *gorm.DB, v model.Vuln, taskID uint) (StoreResult, error) {
	var out StoreResult
	if db == nil {
		return out, nil
	}
	v.ID = 0
	v.Name = strings.TrimSpace(v.Name)
	v.Description = strings.TrimSpace(v.Description)
	// Never persist request payloads in the vuln store.
	v.Request = ""

	targets := ExtractTargets(v.Name, v.Description, v.Response)
	port := 0
	host := ""
	for _, t := range targets {
		if t.Port > 0 {
			port = t.Port
		}
		if t.IP != "" {
			host = t.IP
		} else if t.Host != "" && host == "" {
			host = t.Host
		}
		if port > 0 && host != "" {
			break
		}
	}
	svc := normalizeService("", v.Name, firstTarget(targets), v.Description+"\n"+v.Response)
	key := DedupeKey(v.Name, host, port, svc, evidenceKey(v.Description, v.Response))
	v.Fingerprint = key

	// Preliminary accept (no asset context yet). After linking we
	// re-check against each asset and drop bad links.
	if !Accept(Finding{
		Name:     v.Name,
		Service:  svc,
		Target:   firstTarget(targets),
		Port:     port,
		Evidence: v.Response,
	}) {
		out.Dropped = true
		return out, nil
	}

	if key != "" {
		var existing model.Vuln
		if err := db.Where("fingerprint = ?", key).Order("id ASC").First(&existing).Error; err == nil {
			out.Vuln = existing
			out.Created = false
			if taskID > 0 {
				_ = linkTask(db, existing.ID, taskID)
			}
			n, err := LinkVuln(db, existing, taskID)
			out.Linked = n
			return out, err
		}
	}

	if err := db.Create(&v).Error; err != nil {
		return out, err
	}
	out.Vuln = v
	out.Created = true
	if taskID > 0 {
		_ = linkTask(db, v.ID, taskID)
	}
	n, err := LinkVuln(db, v, taskID)
	if err != nil {
		return out, err
	}
	n, err = pruneInvalidLinks(db, v)
	out.Linked = n
	if n == 0 && isWeakOrUnauth(v.Name, v.Description+"\n"+v.Response) {
		// Service-specific hit that did not land on a corroborated asset.
		if !keptAfterAssets(db, v) {
			_ = db.Where("vuln_id = ?", v.ID).Delete(&model.VulnAssets{}).Error
			_ = db.Exec("DELETE FROM vuln_tasks WHERE vuln_id = ?", v.ID).Error
			_ = db.Where("id = ?", v.ID).Delete(&model.Vuln{}).Error
			out.Dropped = true
			out.Created = false
			out.Linked = 0
			out.Vuln.ID = 0
			return out, nil
		}
	}
	return out, err
}

func keptAfterAssets(db *gorm.DB, v model.Vuln) bool {
	n, _ := pruneInvalidLinks(db, v)
	return n > 0
}

func pruneInvalidLinks(db *gorm.DB, v model.Vuln) (int, error) {
	var rows []model.VulnAssets
	if err := db.Where("vuln_id = ?", v.ID).Find(&rows).Error; err != nil {
		return 0, err
	}
	kept := 0
	for _, r := range rows {
		var a model.Asset
		if err := db.Select("id", "ip", "domain", "hash", "context").First(&a, r.AssetsID).Error; err != nil {
			_ = db.Where("id = ?", r.ID).Delete(&model.VulnAssets{}).Error
			continue
		}
		if !AcceptVuln(v, a.Context) {
			_ = db.Where("id = ?", r.ID).Delete(&model.VulnAssets{}).Error
			continue
		}
		kept++
	}
	return kept, nil
}

func linkTask(db *gorm.DB, vulnID int64, taskID uint) error {
	if vulnID <= 0 || taskID == 0 {
		return nil
	}
	var n int64
	db.Table("vuln_tasks").Where("vuln_id = ? AND task_id = ?", vulnID, taskID).Count(&n)
	if n > 0 {
		return nil
	}
	var projectID *uint
	var row struct{ ProjectID *uint }
	if err := db.Table("scan_tasks").Select("project_id").Where("id = ?", taskID).Take(&row).Error; err == nil {
		projectID = row.ProjectID
	}
	return db.Table("vuln_tasks").Create(map[string]any{"vuln_id": vulnID, "task_id": taskID, "project_id": projectID}).Error
}

// DedupeKey is a stable hash of asset+port+type+normalized evidence so the
// same hit is not stored repeatedly across tasks.
func DedupeKey(name, host string, port int, service, evidence string) string {
	norm := strings.ToLower(strings.Join([]string{
		strings.TrimSpace(name),
		strings.ToLower(strings.TrimSpace(host)),
		strconv.Itoa(port),
		normalizeService(service, name, "", evidence),
		strings.Join(strings.Fields(strings.ToLower(evidence)), " "),
	}, "|"))
	if strings.Trim(norm, "| ") == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(norm))
	return hex.EncodeToString(sum[:])
}

func evidenceKey(desc, resp string) string {
	// Drop obviously volatile fragments so the same finding merges.
	s := strings.ToLower(desc + " " + resp)
	return strings.Join(strings.Fields(s), " ")
}

