package auth

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	RoleAdmin    = "admin"
	RoleReadOnly = "readonly"
	RoleProject  = "project"
)

// User is a console account. The original single admin is migrated into
// this table on first boot so existing credentials keep working.
type User struct {
	ID                   uint       `json:"id" gorm:"primaryKey"`
	Username             string     `json:"username" gorm:"size:64;uniqueIndex;not null"`
	PasswordHash         string     `json:"-" gorm:"size:255;not null"`
	DisplayName          string     `json:"display_name" gorm:"size:100"`
	Role                 string     `json:"role" gorm:"size:16;not null;index"`
	Enabled              bool       `json:"enabled" gorm:"default:true;index"`
	MustChangePassword   bool       `json:"must_change_password"`
	TokenVersion         int        `json:"-"`
	LastLoginAt          *time.Time `json:"last_login_at"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
	Projects             []UserProject `json:"projects,omitempty" gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`
}

func (User) TableName() string { return "users" }

// UserProject assigns a project-scoped user to a project.
type UserProject struct {
	UserID    uint `json:"user_id" gorm:"primaryKey"`
	ProjectID uint `json:"project_id" gorm:"primaryKey;index"`
}

func (UserProject) TableName() string { return "user_projects" }

func ValidRole(role string) bool {
	switch role {
	case RoleAdmin, RoleReadOnly, RoleProject:
		return true
	}
	return false
}

func (u *User) IsAdmin() bool    { return u != nil && u.Role == RoleAdmin }
func (u *User) IsReadOnly() bool { return u != nil && u.Role == RoleReadOnly }
func (u *User) CanWrite() bool   { return u != nil && u.Enabled && u.Role != RoleReadOnly }

// ProjectIDs returns the assigned project list. For admin and readonly
// accounts it returns nil, meaning "all projects".
func (u *User) ProjectIDs() []uint {
	if u == nil || u.Role != RoleProject {
		return nil
	}
	ids := make([]uint, 0, len(u.Projects))
	for _, p := range u.Projects {
		ids = append(ids, p.ProjectID)
	}
	return ids
}

func (u *User) HasProject(id uint) bool {
	if u == nil || !u.Enabled {
		return false
	}
	if u.Role != RoleProject {
		return true
	}
	for _, p := range u.Projects {
		if p.ProjectID == id {
			return true
		}
	}
	return false
}

func NormalizeUsername(s string) string {
	return strings.TrimSpace(s)
}

func ValidateUsername(s string) error {
	s = NormalizeUsername(s)
	if len(s) < 2 || len(s) > 64 {
		return fmt.Errorf("username must be 2-64 characters")
	}
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-'
		if !ok {
			return fmt.Errorf("username may contain letters, digits, underscore, dot and hyphen")
		}
	}
	return nil
}

// PublicUser is the JSON shape returned to the console (no hash).
type PublicUser struct {
	ID                 uint       `json:"id"`
	Username           string     `json:"username"`
	DisplayName        string     `json:"display_name"`
	Role               string     `json:"role"`
	Enabled            bool       `json:"enabled"`
	MustChangePassword bool       `json:"must_change_password"`
	ProjectIDs         []uint     `json:"project_ids"`
	LastLoginAt        *time.Time `json:"last_login_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

func (u User) Public() PublicUser {
	ids := u.ProjectIDs()
	if ids == nil {
		ids = []uint{}
	}
	return PublicUser{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName,
		Role: u.Role, Enabled: u.Enabled, MustChangePassword: u.MustChangePassword,
		ProjectIDs: ids, LastLoginAt: u.LastLoginAt, CreatedAt: u.CreatedAt,
	}
}

func (s *Service) loadUserByID(id uint) (*User, error) {
	var u User
	if err := s.db.Preload("Projects").First(&u, id).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) loadUserByName(name string) (*User, error) {
	var u User
	if err := s.db.Preload("Projects").Where("username = ?", name).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) adminCount(tx *gorm.DB) (int64, error) {
	if tx == nil {
		tx = s.db
	}
	var n int64
	err := tx.Model(&User{}).Where("role = ? AND enabled = ?", RoleAdmin, true).Count(&n).Error
	return n, err
}

func replaceProjects(tx *gorm.DB, userID uint, ids []uint) error {
	if err := tx.Where("user_id = ?", userID).Delete(&UserProject{}).Error; err != nil {
		return err
	}
	seen := map[uint]bool{}
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		if err := tx.Create(&UserProject{UserID: userID, ProjectID: id}).Error; err != nil {
			return err
		}
	}
	return nil
}
