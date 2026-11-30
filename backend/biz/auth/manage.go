package auth

import (
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type CreateUserInput struct {
	Username    string
	Password    string
	DisplayName string
	Role        string
	Enabled     bool
	ProjectIDs  []uint
}

type UpdateUserInput struct {
	DisplayName *string
	Role        *string
	Enabled     *bool
	Password    *string
	ProjectIDs  *[]uint
}

func (s *Service) ListUsers() ([]User, error) {
	var rows []User
	err := s.db.Preload("Projects").Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *Service) GetUser(id uint) (*User, error) {
	return s.loadUserByID(id)
}

func (s *Service) CreateUser(in CreateUserInput) (*User, error) {
	if err := ValidateUsername(in.Username); err != nil {
		return nil, err
	}
	if !ValidRole(in.Role) {
		return nil, fmt.Errorf("role must be admin, readonly or project")
	}
	if len(in.Password) < MinPassword {
		return nil, fmt.Errorf("The password must be at least %d characters", MinPassword)
	}
	if in.Role == RoleProject && len(uniqueUints(in.ProjectIDs)) == 0 {
		return nil, fmt.Errorf("project-only users must be assigned at least one project")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	u := User{
		Username:           NormalizeUsername(in.Username),
		PasswordHash:       string(h),
		DisplayName:        strings.TrimSpace(in.DisplayName),
		Role:               in.Role,
		Enabled:            in.Enabled,
		MustChangePassword: true,
		TokenVersion:       1,
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&u).Error; err != nil {
			if isUniqueErr(err) {
				return fmt.Errorf("that username is already taken")
			}
			return err
		}
		if in.Role == RoleProject {
			return replaceProjects(tx, u.ID, in.ProjectIDs)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.loadUserByID(u.ID)
}

func (s *Service) UpdateUser(actorID, id uint, in UpdateUserInput) (*User, error) {
	u, err := s.loadUserByID(id)
	if err != nil {
		return nil, fmt.Errorf("user not found")
	}
	updates := map[string]any{}
	role := u.Role
	if in.Role != nil {
		if !ValidRole(*in.Role) {
			return nil, fmt.Errorf("role must be admin, readonly or project")
		}
		role = *in.Role
		updates["role"] = role
	}
	if in.DisplayName != nil {
		updates["display_name"] = strings.TrimSpace(*in.DisplayName)
	}
	if in.Enabled != nil {
		if !*in.Enabled && id == actorID {
			return nil, fmt.Errorf("you cannot disable your own account")
		}
		if !*in.Enabled && u.Role == RoleAdmin && role == RoleAdmin {
			n, err := s.adminCount(nil)
			if err != nil {
				return nil, err
			}
			if n <= 1 {
				return nil, fmt.Errorf("the last administrator cannot be disabled")
			}
		}
		updates["enabled"] = *in.Enabled
	}
	if in.Role != nil && u.Role == RoleAdmin && *in.Role != RoleAdmin {
		if id == actorID {
			return nil, fmt.Errorf("you cannot remove your own administrator role")
		}
		n, err := s.adminCount(nil)
		if err != nil {
			return nil, err
		}
		if n <= 1 {
			return nil, fmt.Errorf("the last administrator cannot be demoted")
		}
	}
	if in.Password != nil && *in.Password != "" {
		if len(*in.Password) < MinPassword {
			return nil, fmt.Errorf("The password must be at least %d characters", MinPassword)
		}
		h, err := bcrypt.GenerateFromPassword([]byte(*in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		updates["password_hash"] = string(h)
		updates["must_change_password"] = true
		updates["token_version"] = u.TokenVersion + 1
	}
	if role == RoleProject {
		ids := u.ProjectIDs()
		if in.ProjectIDs != nil {
			ids = *in.ProjectIDs
		}
		if len(uniqueUints(ids)) == 0 {
			return nil, fmt.Errorf("project-only users must be assigned at least one project")
		}
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if len(updates) > 0 {
			if err := tx.Model(&User{}).Where("id = ?", id).Updates(updates).Error; err != nil {
				return err
			}
		}
		if role == RoleProject {
			ids := u.ProjectIDs()
			if in.ProjectIDs != nil {
				ids = *in.ProjectIDs
			}
			return replaceProjects(tx, id, ids)
		}
		if in.Role != nil && *in.Role != RoleProject {
			return tx.Where("user_id = ?", id).Delete(&UserProject{}).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.loadUserByID(id)
}

func (s *Service) DeleteUser(actorID, id uint) error {
	if id == actorID {
		return fmt.Errorf("you cannot delete your own account")
	}
	u, err := s.loadUserByID(id)
	if err != nil {
		return fmt.Errorf("user not found")
	}
	if u.Role == RoleAdmin {
		n, err := s.adminCount(nil)
		if err != nil {
			return err
		}
		if n <= 1 {
			return fmt.Errorf("the last administrator cannot be deleted")
		}
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&UserProject{}).Error; err != nil {
			return err
		}
		return tx.Delete(&User{}, id).Error
	})
}

func uniqueUints(in []uint) []uint {
	seen := map[uint]bool{}
	var out []uint
	for _, id := range in {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func isUniqueErr(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "unique") || strings.Contains(s, "duplicate")
}
