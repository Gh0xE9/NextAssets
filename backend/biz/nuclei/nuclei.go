package nuclei

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// MaxTemplateBytes caps one template's raw YAML.
const MaxTemplateBytes = 256 << 10

// MaxBundleBytes caps the total raw size attached to one scan task. The task
// payload travels over NATS, whose default max payload is 1 MB.
const MaxBundleBytes = 768 << 10

// Template is one Nuclei YAML template held in the library.
type Template struct {
	ID         uint      `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	TemplateID string    `json:"template_id" gorm:"size:200;not null;column:template_id"`
	Name       string    `json:"name" gorm:"size:200;column:name"`
	Author     string    `json:"author" gorm:"size:200;column:author"`
	Severity   string    `json:"severity" gorm:"size:16;column:severity;comment:info/low/medium/high/critical"`
	Tags       string    `json:"tags" gorm:"size:255;column:tags"`
	Raw        string    `json:"-" gorm:"type:text;column:raw"`
	SHA256     string    `json:"sha256" gorm:"size:64;column:sha256"`
	Enabled    bool      `json:"enabled" gorm:"default:true;column:enabled"`
	CreatedAt  time.Time `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt  time.Time `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (Template) TableName() string { return "nuclei_templates" }

func Ensure(db *gorm.DB) error {
	return db.AutoMigrate(&Template{})
}

type parsedInfo struct {
	Name        string     `yaml:"name"`
	Author      string     `yaml:"author"`
	Severity    string     `yaml:"severity"`
	Description string     `yaml:"description"`
	Tags        stringList `yaml:"tags"`
}

// stringList accepts both YAML list form and the comma-separated scalar form
// ("tags: cve,rce") seen in community templates.
type stringList []string

func (s *stringList) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.SequenceNode {
		var items []string
		if err := node.Decode(&items); err != nil {
			return err
		}
		*s = items
		return nil
	}
	var v string
	if err := node.Decode(&v); err != nil {
		return err
	}
	*s = strings.Split(v, ",")
	return nil
}

type parsedTemplate struct {
	ID   string     `yaml:"id"`
	Info parsedInfo `yaml:"info"`
	Type string     `yaml:"type"`
}

func normalizeSeverity(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "critical", "high", "medium", "low", "info":
		return s
	}
	return ""
}

// ParseDocuments splits a multi-document YAML stream (documents separated by
// ---) into validated templates. Bad documents are reported, not fatal.
func ParseDocuments(text string) ([]Template, []string) {
	var out []Template
	var errs []string
	for _, chunk := range splitDocs(text) {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" || chunk == "---" {
			continue
		}
		if len(chunk) > MaxTemplateBytes {
			errs = append(errs, fmt.Sprintf("document #%d is larger than %d bytes; skipped", len(out)+1, MaxTemplateBytes))
			continue
		}
		var pt parsedTemplate
		if err := yaml.Unmarshal([]byte(chunk), &pt); err != nil {
			errs = append(errs, fmt.Sprintf("document #%d is not valid YAML: %v", len(out)+1, err))
			continue
		}
		if strings.TrimSpace(pt.ID) == "" {
			errs = append(errs, fmt.Sprintf("document #%d has no id; skipped", len(out)+1))
			continue
		}
		sev := normalizeSeverity(pt.Info.Severity)
		if pt.Info.Severity != "" && sev == "" {
			errs = append(errs, fmt.Sprintf("document #%d (%s) has an unknown severity %q; skipped", len(out)+1, pt.ID, pt.Info.Severity))
			continue
		}
		clip := func(s string, max int) string {
			r := []rune(strings.TrimSpace(s))
			if len(r) > max {
				return string(r[:max])
			}
			return string(r)
		}
		sum := sha256.Sum256([]byte(chunk))
		out = append(out, Template{
			TemplateID: clip(pt.ID, 200),
			Name:       clip(pt.Info.Name, 200),
			Author:     clip(pt.Info.Author, 200),
			Severity:   sev,
			Tags:       clip(strings.Join(pt.Info.Tags, ","), 255),
			Raw:        chunk,
			SHA256:     hex.EncodeToString(sum[:]),
			Enabled:    true,
		})
	}
	return out, errs
}

// splitDocs splits on --- document markers, keeping --- out of the chunks.
func splitDocs(text string) []string {
	norm := strings.ReplaceAll(text, "\r\n", "\n")
	parts := strings.Split(norm, "\n---")
	out := make([]string, 0, 8)
	for i, p := range parts {
		if i == 0 {
			out = append(out, p)
			continue
		}
		// Drop a leading "-" plus optional newline remnants of the marker.
		p = strings.TrimPrefix(p, "-")
		if idx := strings.IndexByte(p, '\n'); idx >= 0 {
			p = p[idx+1:]
		} else {
			p = ""
		}
		out = append(out, "---\n"+p)
	}
	return out
}

func List(db *gorm.DB, q, severity string, enabled *bool) ([]Template, error) {
	query := db.Model(&Template{})
	if s := strings.TrimSpace(q); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		query = query.Where("LOWER(template_id) LIKE ? OR LOWER(name) LIKE ? OR LOWER(tags) LIKE ? OR LOWER(author) LIKE ?", like, like, like, like)
	}
	if strings.TrimSpace(severity) != "" {
		query = query.Where("severity = ?", strings.TrimSpace(severity))
	}
	if enabled != nil {
		query = query.Where("enabled = ?", *enabled)
	}
	var out []Template
	err := query.Order("id ASC").Limit(5000).Find(&out).Error
	return out, err
}

// Import stores templates that are new (by template_id + sha256) and reports
// the rest. It returns how many rows were created.
func Import(db *gorm.DB, text string) (int, []string, error) {
	tpls, errs := ParseDocuments(text)
	if len(tpls) == 0 && len(errs) > 0 {
		return 0, errs, fmt.Errorf("no valid templates found")
	}
	if len(tpls) == 0 {
		return 0, errs, fmt.Errorf("no templates found; paste Nuclei YAML (multiple documents separated by --- are supported)")
	}
	created := 0
	for _, t := range tpls {
		var n int64
		db.Model(&Template{}).Where("template_id = ? AND sha256 = ?", t.TemplateID, t.SHA256).Count(&n)
		if n > 0 {
			errs = append(errs, fmt.Sprintf("%s: an identical template already exists", t.TemplateID))
			continue
		}
		if err := db.Create(&t).Error; err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", t.TemplateID, err))
			continue
		}
		created++
	}
	return created, errs, nil
}

func SetEnabled(db *gorm.DB, id uint, enabled bool) error {
	res := db.Model(&Template{}).Where("id = ?", id).Update("enabled", enabled)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func Delete(db *gorm.DB, id uint) error {
	return db.Delete(&Template{}, id).Error
}

// Wire is the per-task template payload for scanner nodes.
type Wire struct {
	ID         uint   `json:"id"`
	TemplateID string `json:"template_id"`
	Name       string `json:"name,omitempty"`
	Severity   string `json:"severity,omitempty"`
	Raw        string `json:"raw"`
}

// Bundle returns every enabled template in wire form, ordered by severity
// rank (critical first), capped at MaxBundleBytes total raw size. Templates
// beyond the cap are skipped and reported.
func Bundle(db *gorm.DB) ([]Wire, []string, error) {
	var rows []Template
	order := "CASE severity WHEN 'critical' THEN 0 WHEN 'high' THEN 1 WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END, id ASC"
	if err := db.Where("enabled = ?", true).Order(order).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	var warns []string
	out := make([]Wire, 0, len(rows))
	total := 0
	for _, r := range rows {
		if total+len(r.Raw) > MaxBundleBytes {
			warns = append(warns, fmt.Sprintf("%s skipped: the task template bundle reached %d bytes", r.TemplateID, MaxBundleBytes))
			continue
		}
		total += len(r.Raw)
		out = append(out, Wire{ID: r.ID, TemplateID: r.TemplateID, Name: r.Name, Severity: r.Severity, Raw: r.Raw})
	}
	return out, warns, nil
}
