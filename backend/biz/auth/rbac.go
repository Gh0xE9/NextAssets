package auth

import (
	"errors"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	ctxUser     = "auth.user"
	ctxClaims   = "auth.claims"
	ctxUsername = "username"
	ctxRole     = "role"
	ctxUserID   = "user_id"
)

var (
	ErrForbidden        = errors.New("You do not have permission to do that")
	ErrProjectForbidden = errors.New("You do not have access to this project")
)

func SetContext(c *gin.Context, u *User, claims *Claims) {
	if c == nil || u == nil {
		return
	}
	c.Set(ctxUser, u)
	c.Set(ctxClaims, claims)
	c.Set(ctxUsername, u.Username)
	c.Set(ctxRole, u.Role)
	c.Set(ctxUserID, u.ID)
}

func Current(c *gin.Context) *User {
	if c == nil {
		return nil
	}
	v, ok := c.Get(ctxUser)
	if !ok {
		return nil
	}
	u, _ := v.(*User)
	return u
}

func CurrentID(c *gin.Context) uint {
	if u := Current(c); u != nil {
		return u.ID
	}
	return 0
}

func IsAdmin(c *gin.Context) bool    { return Current(c).IsAdmin() }
func CanWrite(c *gin.Context) bool   { return Current(c).CanWrite() }
func IsReadOnly(c *gin.Context) bool { return Current(c).IsReadOnly() }

// CanAccessProject reports whether the current user may see a project.
func CanAccessProject(c *gin.Context, projectID uint) bool {
	return Current(c).HasProject(projectID)
}

// ScopeProjects restricts a query on a project_id column. Admin and
// readonly users are unscoped; project users are limited to their list.
// If a project user has no assignments, the query matches nothing.
func ScopeProjects(db *gorm.DB, c *gin.Context, column string) *gorm.DB {
	if db == nil {
		return db
	}
	u := Current(c)
	if u == nil {
		return db.Where("1 = 0")
	}
	if u.Role != RoleProject {
		return db
	}
	ids := u.ProjectIDs()
	if len(ids) == 0 {
		return db.Where("1 = 0")
	}
	if column == "" {
		column = "project_id"
	}
	return db.Where(column+" IN ?", ids)
}

// FilterProjectIDs intersects a requested project list with the caller's
// access. A nil request means "all accessible projects".
func FilterProjectIDs(c *gin.Context, requested []uint) ([]uint, error) {
	u := Current(c)
	if u == nil {
		return nil, ErrForbidden
	}
	if u.Role != RoleProject {
		return requested, nil
	}
	allowed := map[uint]bool{}
	for _, id := range u.ProjectIDs() {
		allowed[id] = true
	}
	if len(requested) == 0 {
		return u.ProjectIDs(), nil
	}
	var out []uint
	for _, id := range requested {
		if !allowed[id] {
			return nil, ErrProjectForbidden
		}
		out = append(out, id)
	}
	return out, nil
}

// SessionView is the /auth/me payload.
func SessionView(u *User) gin.H {
	if u == nil {
		return gin.H{}
	}
	ids := u.ProjectIDs()
	return gin.H{
		"id":                     u.ID,
		"username":               u.Username,
		"display_name":           u.DisplayName,
		"role":                   u.Role,
		"must_change_password":   u.MustChangePassword,
		"project_ids":            ids,
		"is_admin":               u.IsAdmin(),
		"can_write":              u.CanWrite(),
		"can_manage_users":       u.IsAdmin(),
		"can_manage_settings":    u.IsAdmin(),
		"can_manage_nodes":       u.IsAdmin(),
	}
}

// CanAccessAsset reports whether a user may see an asset, given the project
// IDs the asset is linked to. Unassigned assets are visible to admin/readonly
// only.
func CanAccessAsset(u *User, projectIDs []uint) bool {
	if u == nil || !u.Enabled {
		return false
	}
	if u.Role != RoleProject {
		return true
	}
	for _, id := range projectIDs {
		if u.HasProject(id) {
			return true
		}
	}
	return false
}

// ProjectScope reports whether the caller is limited to a set of projects.
// When scoped is false the caller may see every project. When scoped is true
// the returned IDs are the only projects they may see (possibly none).
func ProjectScope(c *gin.Context) (ids []uint, scoped bool) {
	u := Current(c)
	if u == nil || u.Role != RoleProject {
		return nil, false
	}
	return u.ProjectIDs(), true
}
