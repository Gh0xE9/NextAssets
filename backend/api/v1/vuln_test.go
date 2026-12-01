package v1

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func vulnTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&node.Project{}, &node.ScanTask{}, &model.Asset{}, &model.Vuln{}, &model.VulnAssets{}, &node.VulnTask{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func seedVulnProjects(t *testing.T, db *gorm.DB) (mine, other model.Vuln) {
	t.Helper()
	p1 := node.Project{Name: "proj-mine"}
	p2 := node.Project{Name: "proj-other"}
	if err := db.Create(&p1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&p2).Error; err != nil {
		t.Fatal(err)
	}
	t1 := node.ScanTask{Name: "task-mine", ProjectID: &p1.ID, Status: "completed"}
	t2 := node.ScanTask{Name: "task-other", ProjectID: &p2.ID, Status: "completed"}
	if err := db.Create(&t1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&t2).Error; err != nil {
		t.Fatal(err)
	}
	a1 := model.Asset{IP: "192.0.2.10", Hash: "hash-mine", Context: `{"port":22,"service":"ssh"}`}
	a2 := model.Asset{IP: "192.0.2.20", Hash: "hash-other", Context: `{"port":22,"service":"ssh"}`}
	if err := db.Create(&a1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&a2).Error; err != nil {
		t.Fatal(err)
	}
	mine = model.Vuln{Name: "SSH 弱口令", Risk: "high", Status: 0, Fingerprint: "fp-mine"}
	other = model.Vuln{Name: "SSH 弱口令", Risk: "high", Status: 0, Fingerprint: "fp-other"}
	if err := db.Create(&mine).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VulnAssets{VulnID: mine.ID, AssetsID: a1.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.VulnAssets{VulnID: other.ID, AssetsID: a2.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&node.VulnTask{VulnID: mine.ID, TaskID: t1.ID, ProjectID: &p1.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&node.VulnTask{VulnID: other.ID, TaskID: t2.ID, ProjectID: &p2.ID}).Error; err != nil {
		t.Fatal(err)
	}
	return mine, other
}

func vulnListRouter(h *VulnHandler, u *auth.User) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		auth.SetContext(c, u, nil)
		c.Next()
	})
	h.RegisterRoutes(r.Group("/api/v1"))
	return r
}

func TestVulnListScopesProjectRole(t *testing.T) {
	db := vulnTestDB(t)
	mine, other := seedVulnProjects(t, db)
	h := NewVulnHandler(db)

	admin := vulnListRouter(h, &auth.User{ID: 1, Username: "admin", Role: auth.RoleAdmin, Enabled: true})
	w := httptest.NewRecorder()
	admin.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/vulns?page_size=50", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("admin list status %d: %s", w.Code, w.Body.String())
	}
	var adminBody struct {
		Total int       `json:"total"`
		List  []VulnRow `json:"list"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &adminBody); err != nil {
		t.Fatal(err)
	}
	if adminBody.Total != 2 || len(adminBody.List) != 2 {
		t.Fatalf("admin should see both findings, got total=%d n=%d", adminBody.Total, len(adminBody.List))
	}

	readonly := vulnListRouter(h, &auth.User{ID: 2, Username: "ro", Role: auth.RoleReadOnly, Enabled: true})
	w = httptest.NewRecorder()
	readonly.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/vulns?page_size=50", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("readonly list status %d: %s", w.Code, w.Body.String())
	}
	var roBody struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &roBody); err != nil {
		t.Fatal(err)
	}
	if roBody.Total != 2 {
		t.Fatalf("readonly should see both findings, got total=%d", roBody.Total)
	}

	pm := vulnListRouter(h, &auth.User{
		ID: 3, Username: "pm", Role: auth.RoleProject, Enabled: true,
		Projects: []auth.UserProject{{UserID: 3, ProjectID: 1}},
	})
	w = httptest.NewRecorder()
	pm.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/vulns?page_size=50", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("project list status %d: %s", w.Code, w.Body.String())
	}
	var pmBody struct {
		Total int       `json:"total"`
		List  []VulnRow `json:"list"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &pmBody); err != nil {
		t.Fatal(err)
	}
	if pmBody.Total != 1 || len(pmBody.List) != 1 || pmBody.List[0].ID != mine.ID {
		t.Fatalf("project member should only see project 1, got %+v", pmBody)
	}

	w = httptest.NewRecorder()
	pm.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/vulns/"+strconv.FormatInt(other.ID, 10), nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("project member should not load out-of-scope vuln, got %d: %s", w.Code, w.Body.String())
	}

	none := vulnListRouter(h, &auth.User{ID: 4, Username: "empty", Role: auth.RoleProject, Enabled: true})
	w = httptest.NewRecorder()
	none.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/vulns", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("empty project member status %d: %s", w.Code, w.Body.String())
	}
	var emptyBody struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &emptyBody); err != nil {
		t.Fatal(err)
	}
	if emptyBody.Total != 0 {
		t.Fatalf("project member with no projects should see nothing, got %d", emptyBody.Total)
	}
}
