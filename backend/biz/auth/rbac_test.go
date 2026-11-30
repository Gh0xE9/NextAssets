package auth

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func rbacDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&User{}, &UserProject{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func hash(t *testing.T, pw string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(h)
}

func TestUserAccessAndLastAdminGuards(t *testing.T) {
	db := rbacDB(t)
	s := &Service{db: db, fails: map[string]*failState{}}
	admin := User{Username: "admin", PasswordHash: hash(t, "adminpass"), Role: RoleAdmin, Enabled: true, TokenVersion: 1}
	ro := User{Username: "viewer", PasswordHash: hash(t, "viewerpass"), Role: RoleReadOnly, Enabled: true, TokenVersion: 1}
	po := User{Username: "alice", PasswordHash: hash(t, "alicepass"), Role: RoleProject, Enabled: true, TokenVersion: 1}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ro).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&po).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&UserProject{UserID: po.ID, ProjectID: 7}).Error; err != nil {
		t.Fatal(err)
	}
	po, _ = *mustUser(t, s, po.ID), struct{}{}
	loaded, err := s.loadUserByID(po.ID)
	if err != nil {
		t.Fatal(err)
	}
	po = *loaded

	if !admin.IsAdmin() || admin.IsReadOnly() || !admin.CanWrite() || !admin.HasProject(99) {
		t.Fatal("admin checks")
	}
	if ro.CanWrite() || !ro.HasProject(99) || !ro.IsReadOnly() {
		t.Fatal("readonly checks")
	}
	if !po.CanWrite() || po.HasProject(8) || !po.HasProject(7) || po.ProjectIDs()[0] != 7 {
		t.Fatal("project-only checks")
	}

	// Last admin cannot be deleted, disabled or demoted.
	if err := s.DeleteUser(admin.ID, admin.ID); err == nil {
		t.Fatal("cannot delete self")
	}
	if err := s.DeleteUser(ro.ID, admin.ID); err == nil {
		t.Fatal("cannot delete last admin")
	}
	off := false
	if _, err := s.UpdateUser(admin.ID, admin.ID, UpdateUserInput{Enabled: &off}); err == nil {
		t.Fatal("cannot disable self")
	}
	role := RoleReadOnly
	if _, err := s.UpdateUser(admin.ID, admin.ID, UpdateUserInput{Role: &role}); err == nil {
		t.Fatal("cannot demote self")
	}

	// A second admin can be added; the first can then be left as last after deleting the second.
	u, err := s.CreateUser(CreateUserInput{Username: "boss", Password: "boss-pass-1", Role: RoleAdmin, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(admin.ID, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(CreateUserInput{Username: "eve", Password: "short", Role: RoleReadOnly, Enabled: true}); err == nil {
		t.Fatal("short password")
	}
	if _, err := s.CreateUser(CreateUserInput{Username: "eve", Password: "longenough", Role: RoleProject, Enabled: true}); err == nil {
		t.Fatal("project user needs a project")
	}

	// FilterProjectIDs
	c := ginContext(po)
	ids, err := FilterProjectIDs(c, []uint{7})
	if err != nil || len(ids) != 1 {
		t.Fatalf("allow 7: %v %v", ids, err)
	}
	if _, err := FilterProjectIDs(c, []uint{8}); err == nil {
		t.Fatal("must reject project 8")
	}
	all, err := FilterProjectIDs(c, nil)
	if err != nil || len(all) != 1 || all[0] != 7 {
		t.Fatalf("default scope: %v %v", all, err)
	}
	cAdmin := ginContext(admin)
	req, err := FilterProjectIDs(cAdmin, []uint{1, 2})
	if err != nil || len(req) != 2 {
		t.Fatalf("admin passthrough: %v %v", req, err)
	}

	if CanAccessAsset(&po, []uint{9}) || !CanAccessAsset(&po, []uint{7, 9}) || !CanAccessAsset(&ro, nil) {
		t.Fatal("asset access")
	}
}

func TestTokenVersionAndDisabledReject(t *testing.T) {
	db := rbacDB(t)
	s := &Service{db: db, fails: map[string]*failState{}, secret: []byte("0123456789abcdef0123456789abcdef")}
	u := User{Username: "admin", PasswordHash: hash(t, "adminpass"), Role: RoleAdmin, Enabled: true, TokenVersion: 1}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	tok, _, err := s.issue(&u)
	if err != nil {
		t.Fatal(err)
	}
	if _, got, err := s.Verify(tok); err != nil || got.Username != "admin" || got.Role != RoleAdmin {
		t.Fatalf("verify: %v %+v", err, got)
	}
	// Role change in DB is honored even if the token still says admin? We bump version on password
	// but for role we should also reject stale version when we bump it. Here we only change role
	// without bumping: Verify overwrites claims.Role from DB.
	db.Model(&u).Update("role", RoleReadOnly)
	claims, got, err := s.Verify(tok)
	if err != nil || got.Role != RoleReadOnly || claims.Role != RoleReadOnly {
		t.Fatalf("role must come from DB: %v %v %v", err, got, claims)
	}
	// Disabled accounts lose their session.
	db.Model(&u).Update("enabled", false)
	if _, _, err := s.Verify(tok); err == nil {
		t.Fatal("disabled user must not verify")
	}
	db.Model(&u).Updates(map[string]any{"enabled": true, "token_version": 2})
	if _, _, err := s.Verify(tok); err == nil {
		t.Fatal("old token version must not verify")
	}
}

func ginContext(u User) *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	SetContext(c, &u, &Claims{Username: u.Username, UserID: u.ID, Role: u.Role})
	return c
}

func mustUser(t *testing.T, s *Service, id uint) *User {
	t.Helper()
	u, err := s.loadUserByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
