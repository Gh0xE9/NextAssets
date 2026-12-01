package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/big"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/golang-jwt/jwt/v4"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const (
	KeyPrefix     = "auth."
	keyUsername   = "auth.admin_username"
	keyHash       = "auth.admin_password_hash"
	keySecret     = "auth.jwt_secret"
	keyVersion    = "auth.token_version"
	keyMustChange = "auth.must_change_password"

	CookieName  = "na_session"
	TokenTTL    = 12 * time.Hour
	MinPassword = 8
)

var (
	ErrBadCredentials = errors.New("Incorrect username or password")
	ErrLocked         = errors.New("Too many failed sign-in attempts; try again later")
	ErrDisabled       = errors.New("This account is disabled")
)

type Service struct {
	db *gorm.DB

	mu     sync.RWMutex
	secret []byte

	failMu sync.Mutex
	fails  map[string]*failState
}

type failState struct {
	count int
	until time.Time
}

type Claims struct {
	Username string `json:"username"`
	UserID   uint   `json:"uid"`
	Role     string `json:"role"`
	Version  int    `json:"ver"`
	jwt.RegisteredClaims
}

func Init(db *gorm.DB) (*Service, error) {
	s := &Service{db: db, fails: map[string]*failState{}}
	if err := db.AutoMigrate(&User{}, &UserProject{}); err != nil {
		return nil, fmt.Errorf("failed to migrate users: %w", err)
	}

	secret := os.Getenv("NEXTASSETS_JWT_SECRET")
	if secret == "" {
		secret = node.GetSetting(db, keySecret)
	}
	if secret == "" {
		secret = randomHex(32)
		if err := node.SaveSettings(db, map[string]string{keySecret: secret}); err != nil {
			return nil, fmt.Errorf("failed to save the signing key: %w", err)
		}
	}
	if len(secret) < 32 {
		return nil, fmt.Errorf("NEXTASSETS_JWT_SECRET must be at least 32 characters")
	}
	s.secret = []byte(secret)

	if err := s.bootstrapAdmin(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) bootstrapAdmin() error {
	var n int64
	if err := s.db.Model(&User{}).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		// Existing install: optionally reset the bootstrap admin password.
		if os.Getenv("NEXTASSETS_ADMIN_RESET") == "1" {
			return s.resetBootstrapAdmin()
		}
		return nil
	}

	user := strings.TrimSpace(os.Getenv("NEXTASSETS_ADMIN_USER"))
	if user == "" {
		user = node.GetSetting(s.db, keyUsername)
	}
	if user == "" {
		user = "admin"
	}
	hash := node.GetSetting(s.db, keyHash)
	mustChange := node.GetSetting(s.db, keyMustChange) == "true"
	generated := false
	pass := os.Getenv("NEXTASSETS_ADMIN_PASSWORD")
	reset := os.Getenv("NEXTASSETS_ADMIN_RESET") == "1"

	if hash != "" && !reset && pass == "" {
		// Migrate the existing single-admin hash into the users table.
		u := User{
			Username:           user,
			PasswordHash:       hash,
			DisplayName:        "Administrator",
			Role:               RoleAdmin,
			Enabled:            true,
			MustChangePassword: mustChange,
			TokenVersion:       atoi(node.GetSetting(s.db, keyVersion)),
		}
		if err := s.db.Create(&u).Error; err != nil {
			return fmt.Errorf("failed to migrate the admin account: %w", err)
		}
		log.Printf("NextAssets admin account migrated to the users table (username: %s)", user)
		return nil
	}

	if pass == "" {
		pass = randomPassword(16)
		generated = true
		mustChange = true
	}
	if len(pass) < MinPassword {
		return fmt.Errorf("NEXTASSETS_ADMIN_PASSWORD must be at least %d characters", MinPassword)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u := User{
		Username:           user,
		PasswordHash:       string(h),
		DisplayName:        "Administrator",
		Role:               RoleAdmin,
		Enabled:            true,
		MustChangePassword: mustChange || generated,
		TokenVersion:       1,
	}
	if err := s.db.Create(&u).Error; err != nil {
		return fmt.Errorf("failed to initialize the admin account: %w", err)
	}
	// Keep the legacy keys in sync so older tooling still sees an admin hash.
	_ = node.SaveSettings(s.db, map[string]string{
		keyUsername:   user,
		keyHash:       string(h),
		keyVersion:    "1",
		keyMustChange: strconv.FormatBool(u.MustChangePassword),
	})
	if generated {
		log.Printf("================================================================")
		log.Printf(" NextAssets admin account initialized")
		log.Printf("   Username: %s", user)
		log.Printf("   Initial password: %s", pass)
		log.Printf(" This password is shown only in this log. Change it right after the first sign-in.")
		log.Printf("================================================================")
	} else {
		log.Printf("NextAssets admin account initialized (username: %s, password from NEXTASSETS_ADMIN_PASSWORD)", user)
	}
	return nil
}

func (s *Service) resetBootstrapAdmin() error {
	user := strings.TrimSpace(os.Getenv("NEXTASSETS_ADMIN_USER"))
	if user == "" {
		user = "admin"
	}
	pass := os.Getenv("NEXTASSETS_ADMIN_PASSWORD")
	generated := false
	if pass == "" {
		pass = randomPassword(16)
		generated = true
	}
	if len(pass) < MinPassword {
		return fmt.Errorf("NEXTASSETS_ADMIN_PASSWORD must be at least %d characters", MinPassword)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	var u User
	err = s.db.Where("username = ?", user).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		u = User{Username: user, DisplayName: "Administrator", Role: RoleAdmin, Enabled: true}
		u.PasswordHash = string(h)
		u.MustChangePassword = generated
		u.TokenVersion = 1
		if err := s.db.Create(&u).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		updates := map[string]any{
			"password_hash":        string(h),
			"must_change_password": generated,
			"enabled":              true,
			"role":                 RoleAdmin,
			"token_version":        u.TokenVersion + 1,
		}
		if err := s.db.Model(&u).Updates(updates).Error; err != nil {
			return err
		}
	}
	if generated {
		log.Printf("================================================================")
		log.Printf(" NextAssets admin password was reset (NEXTASSETS_ADMIN_RESET=1)")
		log.Printf("   Username: %s", user)
		log.Printf("   Initial password: %s", pass)
		log.Printf(" This password is shown only in this log. Change it right after the first sign-in.")
		log.Printf("================================================================")
	} else {
		log.Printf("NextAssets admin password was reset from NEXTASSETS_ADMIN_PASSWORD (username: %s)", user)
	}
	return nil
}

// Username is the bootstrap admin username (kept for compatibility).
func (s *Service) Username() string {
	var u User
	if err := s.db.Where("role = ? AND enabled = ?", RoleAdmin, true).Order("id ASC").First(&u).Error; err == nil {
		return u.Username
	}
	return "admin"
}

func (s *Service) MustChangePassword() bool {
	var u User
	if err := s.db.Where("role = ?", RoleAdmin).Order("id ASC").First(&u).Error; err == nil {
		return u.MustChangePassword
	}
	return false
}

func (s *Service) Login(clientKey, username, password string) (string, time.Time, *User, error) {
	if s.locked(clientKey) {
		return "", time.Time{}, nil, ErrLocked
	}
	u, err := s.loadUserByName(username)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		s.recordFail(clientKey)
		return "", time.Time{}, nil, ErrBadCredentials
	}
	if !u.Enabled {
		s.recordFail(clientKey)
		return "", time.Time{}, nil, ErrDisabled
	}
	s.clearFails(clientKey)
	now := time.Now()
	_ = s.db.Model(u).Update("last_login_at", now).Error
	u.LastLoginAt = &now
	tok, exp, err := s.issue(u)
	return tok, exp, u, err
}

// IssueSession mints a short-lived console session JWT for the user.
// Used for in-process API dispatch; the token is not logged.
func (s *Service) IssueSession(u *User) (string, time.Time, error) {
	return s.issue(u)
}

func (s *Service) issue(u *User) (string, time.Time, error) {
	s.mu.RLock()
	secret := s.secret
	s.mu.RUnlock()
	exp := time.Now().Add(TokenTTL)
	claims := Claims{
		Username: u.Username,
		UserID:   u.ID,
		Role:     u.Role,
		Version:  u.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatUint(uint64(u.ID), 10),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "nextassets",
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	return tok, exp, err
}

func (s *Service) Verify(token string) (*Claims, *User, error) {
	s.mu.RLock()
	secret := s.secret
	s.mu.RUnlock()
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (interface{}, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, jwt.ErrSignatureInvalid
		}
		return secret, nil
	})
	if err != nil || !parsed.Valid {
		return nil, nil, errors.New("The session is invalid or has expired")
	}
	u, err := s.loadUserByID(claims.UserID)
	if err != nil || !u.Enabled {
		return nil, nil, errors.New("The session has ended; sign in again")
	}
	if u.TokenVersion != claims.Version || u.Username != claims.Username {
		return nil, nil, errors.New("The session has ended; sign in again")
	}
	// Authorization always uses the database role, never a stale token claim.
	claims.Role = u.Role
	return claims, u, nil
}

func (s *Service) ChangePassword(userID uint, oldPw, newPw string) (string, time.Time, error) {
	if len(newPw) < MinPassword {
		return "", time.Time{}, fmt.Errorf("The new password must be at least %d characters", MinPassword)
	}
	if oldPw == newPw {
		return "", time.Time{}, errors.New("The new password must differ from the current one")
	}
	u, err := s.loadUserByID(userID)
	if err != nil {
		return "", time.Time{}, errors.New("The session has ended; sign in again")
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(oldPw)) != nil {
		return "", time.Time{}, errors.New("The current password is incorrect")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(newPw), bcrypt.DefaultCost)
	if err != nil {
		return "", time.Time{}, err
	}
	u.PasswordHash = string(h)
	u.MustChangePassword = false
	u.TokenVersion++
	if err := s.db.Model(u).Updates(map[string]any{
		"password_hash":        u.PasswordHash,
		"must_change_password": false,
		"token_version":        u.TokenVersion,
	}).Error; err != nil {
		return "", time.Time{}, err
	}
	return s.issue(u)
}

func (s *Service) locked(key string) bool {
	s.failMu.Lock()
	defer s.failMu.Unlock()
	f := s.fails[key]
	return f != nil && time.Now().Before(f.until)
}

func (s *Service) recordFail(key string) {
	s.failMu.Lock()
	defer s.failMu.Unlock()
	f := s.fails[key]
	if f == nil {
		f = &failState{}
		s.fails[key] = f
	}
	f.count++
	if f.count >= 5 {
		f.until = time.Now().Add(5 * time.Minute)
		f.count = 0
	}
}

func (s *Service) clearFails(key string) {
	s.failMu.Lock()
	defer s.failMu.Unlock()
	delete(s.fails, key)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func randomPassword(n int) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"
	out := make([]byte, n)
	for i := range out {
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}
		out[i] = alphabet[k.Int64()]
	}
	return string(out)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func (s *Service) DB() *gorm.DB { return s.db }
