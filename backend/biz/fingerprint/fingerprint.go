package fingerprint

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

// Rule is one user-maintainable fingerprint. Every provided pattern must match
// (AND). It is serialized verbatim into scan-task payloads, so the JSON tags
// are the wire contract with the scanner agent.
type Rule struct {
	ID        uint      `json:"id" gorm:"primaryKey;autoIncrement;column:id"`
	Name      string    `json:"name" gorm:"size:100;not null;column:name;comment:产品名，如 Nginx"`
	Category  string    `json:"category" gorm:"size:50;column:category;comment:分类，如 中间件/CDN/开发框架"`
	Header    string    `json:"header" gorm:"size:100;column:header;comment:匹配的响应头名称"`
	HeaderRe  string    `json:"header_re" gorm:"size:512;column:header_re"`
	BodyRe    string    `json:"body_re" gorm:"size:512;column:body_re"`
	TitleRe   string    `json:"title_re" gorm:"size:512;column:title_re"`
	IconHash  string    `json:"icon_hash" gorm:"size:255;column:icon_hash;comment:favicon md5，逗号分隔"`
	VersionRe string    `json:"version_re" gorm:"size:512;column:version_re;comment:从命中内容里提取版本号"`
	Enabled   bool      `json:"enabled" gorm:"default:true;column:enabled"`
	Comment   string    `json:"comment" gorm:"size:255;column:comment"`
	CreatedAt time.Time `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt time.Time `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (Rule) TableName() string { return "fingerprint_rules" }

// Validate checks the regexes compile and the fields are within limits.
func (r Rule) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("the rule name is required")
	}
	if len([]rune(r.Name)) > 100 || len([]rune(r.Category)) > 50 || len([]rune(r.Comment)) > 255 {
		return fmt.Errorf("name / category / comment are too long")
	}
	if len([]rune(r.Header)) > 100 {
		return fmt.Errorf("header is too long (max 100)")
	}
	if len([]rune(r.IconHash)) > 255 {
		return fmt.Errorf("icon_hash is too long (max 255)")
	}
	for field, v := range map[string]string{"header_re": r.HeaderRe, "body_re": r.BodyRe, "title_re": r.TitleRe, "version_re": r.VersionRe} {
		if len([]rune(v)) > 512 {
			return fmt.Errorf("%s is too long (max 512)", field)
		}
	}
	if r.Header != "" && r.HeaderRe == "" {
		return fmt.Errorf("a header rule needs header_re")
	}
	if r.Header == "" && r.HeaderRe != "" {
		return fmt.Errorf("header_re needs the header name")
	}
	if r.HeaderRe == "" && r.BodyRe == "" && r.TitleRe == "" && r.IconHash == "" {
		return fmt.Errorf("provide at least one pattern: header_re, body_re, title_re or icon_hash")
	}
	for _, p := range []string{r.HeaderRe, r.BodyRe, r.TitleRe, r.VersionRe} {
		if p == "" {
			continue
		}
		if _, err := regexp.Compile(p); err != nil {
			return fmt.Errorf("invalid regex %q: %v", p, err)
		}
	}
	return nil
}

// Ensure migrates the table. Built-in products live in the scanner engine; this
// table starts empty and holds only user-maintained rules.
func Ensure(db *gorm.DB) error {
	return db.AutoMigrate(&Rule{})
}

func List(db *gorm.DB, q, category string, enabled *bool) ([]Rule, error) {
	query := db.Model(&Rule{})
	if s := strings.TrimSpace(q); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		query = query.Where("LOWER(name) LIKE ? OR LOWER(category) LIKE ? OR LOWER(comment) LIKE ?", like, like, like)
	}
	if strings.TrimSpace(category) != "" {
		query = query.Where("category = ?", strings.TrimSpace(category))
	}
	if enabled != nil {
		query = query.Where("enabled = ?", *enabled)
	}
	var out []Rule
	err := query.Order("id ASC").Limit(2000).Find(&out).Error
	return out, err
}

func Create(db *gorm.DB, r Rule) (Rule, error) {
	r.ID = 0
	if err := r.Validate(); err != nil {
		return r, err
	}
	r.Enabled = true
	if err := db.Create(&r).Error; err != nil {
		return r, err
	}
	return r, nil
}

func Update(db *gorm.DB, id uint, patch Rule) (Rule, error) {
	var cur Rule
	if err := db.First(&cur, id).Error; err != nil {
		return cur, err
	}
	if patch.Name != "" {
		cur.Name = patch.Name
	}
	cur.Category = patch.Category
	cur.Header = patch.Header
	cur.HeaderRe = patch.HeaderRe
	cur.BodyRe = patch.BodyRe
	cur.TitleRe = patch.TitleRe
	cur.IconHash = patch.IconHash
	cur.VersionRe = patch.VersionRe
	cur.Comment = patch.Comment
	if err := cur.Validate(); err != nil {
		return cur, err
	}
	if err := db.Model(&cur).Updates(map[string]any{
		"name": cur.Name, "category": cur.Category, "header": cur.Header,
		"header_re": cur.HeaderRe, "body_re": cur.BodyRe, "title_re": cur.TitleRe,
		"icon_hash": cur.IconHash, "version_re": cur.VersionRe, "comment": cur.Comment,
	}).Error; err != nil {
		return cur, err
	}
	return cur, nil
}

func SetEnabled(db *gorm.DB, id uint, enabled bool) error {
	res := db.Model(&Rule{}).Where("id = ?", id).Update("enabled", enabled)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func Delete(db *gorm.DB, id uint) error {
	return db.Delete(&Rule{}, id).Error
}

// Wire is the payload shape sent to scanner nodes. Field order and tags must
// stay in sync with the agent's parser.
type Wire struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Category  string `json:"category,omitempty"`
	Header    string `json:"header,omitempty"`
	HeaderRe  string `json:"header_re,omitempty"`
	BodyRe    string `json:"body_re,omitempty"`
	TitleRe   string `json:"title_re,omitempty"`
	IconHash  string `json:"icon_hash,omitempty"`
	VersionRe string `json:"version_re,omitempty"`
}

// WireRules returns every enabled rule in wire form.
func WireRules(db *gorm.DB) []Wire {
	var rows []Rule
	if err := db.Where("enabled = ?", true).Order("id ASC").Limit(5000).Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]Wire, 0, len(rows))
	for _, r := range rows {
		out = append(out, Wire{
			ID: r.ID, Name: r.Name, Category: r.Category, Header: r.Header,
			HeaderRe: r.HeaderRe, BodyRe: r.BodyRe, TitleRe: r.TitleRe,
			IconHash: r.IconHash, VersionRe: r.VersionRe,
		})
	}
	return out
}

// importRow is the accepted YAML/JSON shape for batch import.
type importRow struct {
	Name      string `yaml:"name" json:"name"`
	Category  string `yaml:"category" json:"category"`
	Header    string `yaml:"header" json:"header"`
	HeaderRe  string `yaml:"header_re" json:"header_re"`
	BodyRe    string `yaml:"body_re" json:"body_re"`
	TitleRe   string `yaml:"title_re" json:"title_re"`
	IconHash  string `yaml:"icon_hash" json:"icon_hash"`
	VersionRe string `yaml:"version_re" json:"version_re"`
	Comment   string `yaml:"comment" json:"comment"`
	Enabled   *bool  `yaml:"enabled" json:"enabled"`
}

// Import accepts a JSON array or a YAML list (single or multi document) and
// creates the rules. Returns the number created and per-row errors.
func Import(db *gorm.DB, text string) (int, []string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil, fmt.Errorf("the import text is empty")
	}
	var rows []importRow
	dec := yaml.NewDecoder(strings.NewReader(text))
	for {
		var page []importRow
		err := dec.Decode(&page)
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			// Not a list document: try a single object, then JSON.
			break
		}
		rows = append(rows, page...)
	}
	if len(rows) == 0 {
		var one importRow
		if err := yaml.Unmarshal([]byte(text), &one); err == nil && one.Name != "" {
			rows = []importRow{one}
		}
	}
	if len(rows) == 0 {
		return 0, nil, fmt.Errorf("no rules found; expected a YAML list or a JSON array of rule objects")
	}
	created, errs := 0, []string{}
	for i, row := range rows {
		r := Rule{
			Name: row.Name, Category: row.Category, Header: row.Header,
			HeaderRe: row.HeaderRe, BodyRe: row.BodyRe, TitleRe: row.TitleRe,
			IconHash: row.IconHash, VersionRe: row.VersionRe, Comment: row.Comment,
			Enabled: row.Enabled == nil || *row.Enabled,
		}
		if err := r.Validate(); err != nil {
			errs = append(errs, fmt.Sprintf("#%d %s: %v", i+1, row.Name, err))
			continue
		}
		var n int64
		db.Model(&Rule{}).Where("name = ? AND header_re = ? AND body_re = ? AND title_re = ? AND icon_hash = ?",
			r.Name, r.HeaderRe, r.BodyRe, r.TitleRe, r.IconHash).Count(&n)
		if n > 0 {
			errs = append(errs, fmt.Sprintf("#%d %s: an identical rule already exists", i+1, row.Name))
			continue
		}
		if err := db.Create(&r).Error; err != nil {
			errs = append(errs, fmt.Sprintf("#%d %s: %v", i+1, row.Name, err))
			continue
		}
		created++
	}
	return created, errs, nil
}

// Match reports whether the rule hits the given response parts. All provided
// patterns must match; the version is extracted from the first matching source.
func Match(r Rule, header httpHeader, body, title, iconHash string) (bool, string) {
	get := func(name string) string { return header.Get(name) }
	if r.Header != "" {
		v := get(r.Header)
		if v == "" {
			return false, ""
		}
		re, err := regexp.Compile(r.HeaderRe)
		if err != nil || !re.MatchString(v) {
			return false, ""
		}
	}
	if r.BodyRe != "" {
		re, err := regexp.Compile(r.BodyRe)
		if err != nil || !re.MatchString(body) {
			return false, ""
		}
	}
	if r.TitleRe != "" {
		re, err := regexp.Compile(r.TitleRe)
		if err != nil || !re.MatchString(title) {
			return false, ""
		}
	}
	if r.IconHash != "" {
		ok := false
		for _, h := range strings.Split(r.IconHash, ",") {
			if strings.TrimSpace(strings.ToLower(h)) == strings.ToLower(iconHash) {
				ok = true
				break
			}
		}
		if !ok {
			return false, ""
		}
	}
	if r.VersionRe != "" {
		re, err := regexp.Compile(r.VersionRe)
		if err == nil {
			src := get(r.Header)
			if src == "" {
				src = body
			}
			if src == "" {
				src = title
			}
			if m := re.FindStringSubmatch(src); len(m) > 1 {
				return true, m[1]
			}
		}
	}
	return true, ""
}

// httpHeader is the small surface of http.Header needed by Match, so callers
// can pass plain maps in tests.
type httpHeader interface {
	Get(key string) string
}

// Header wraps a plain map into the header interface used by Match.
type Header map[string]string

func (h Header) Get(key string) string {
	if v, ok := h[key]; ok {
		return v
	}
	for k, v := range h {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}

// TestRequest is the offline rule test payload.
type TestRequest struct {
	Headers  map[string]string `json:"headers"`
	Body     string            `json:"body"`
	Title    string            `json:"title"`
	IconHash string            `json:"icon_hash"`
}

// TestAll runs every enabled rule against the sample and returns the hits.
func TestAll(db *gorm.DB, req TestRequest) ([]map[string]any, error) {
	rows, err := List(db, "", "", boolPtr(true))
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		if hit, ver := Match(r, Header(req.Headers), req.Body, req.Title, req.IconHash); hit {
			out = append(out, map[string]any{"id": r.ID, "name": r.Name, "category": r.Category, "version": ver})
		}
	}
	return out, nil
}

func boolPtr(v bool) *bool { return &v }
