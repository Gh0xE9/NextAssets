// Package auth implements the platform's administrator login.
//
// There is a single administrator account. Its bcrypt hash, the JWT signing
// secret and a token version live in system_settings under the reserved
// "auth." prefix, which the settings API never reads or writes.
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
	ErrBadCredentials = errors.New("用户名或密码错误")
	ErrLocked         = errors.New("登录失败次数过多,请稍后再试")
)

// Service holds the cached auth state.
type Service struct {
	db *gorm.DB

	mu       sync.RWMutex
	secret   []byte
	version  int
	username string

	failMu sync.Mutex
	fails  map[string]*failState
}

type failState struct {
	count int
	until time.Time
}

// Claims carried in the session token.
type Claims struct {
	Username string `json:"username"`
	Version  int    `json:"ver"`
	jwt.RegisteredClaims
}

// Init loads or creates the admin account and signing secret.
//
// Environment variables:
//   - NEXTASSETS_ADMIN_USER      admin username for first start (default "admin")
//   - NEXTASSETS_ADMIN_PASSWORD  admin password for first start; when unset a random
//     one is generated and printed once to the log
//   - NEXTASSETS_ADMIN_RESET=1   reset the admin password from NEXTASSETS_ADMIN_PASSWORD
//     (or a new random one) on this start
//   - NEXTASSETS_JWT_SECRET      optional fixed signing secret (otherwise generated and stored)
func Init(db *gorm.DB) (*Service, error) {
	s := &Service{db: db, fails: map[string]*failState{}}

	secret := os.Getenv("NEXTASSETS_JWT_SECRET")
	if secret == "" {
		secret = node.GetSetting(db, keySecret)
	}
	if secret == "" {
		secret = randomHex(32)
		if err := node.SaveSettings(db, map[string]string{keySecret: secret}); err != nil {
			return nil, fmt.Errorf("保存签名密钥失败: %w", err)
		}
	}
	if len(secret) < 32 {
		return nil, fmt.Errorf("NEXTASSETS_JWT_SECRET 至少需要 32 个字符")
	}
	s.secret = []byte(secret)
	s.version, _ = strconv.Atoi(node.GetSetting(db, keyVersion))

	hash := node.GetSetting(db, keyHash)
	reset := os.Getenv("NEXTASSETS_ADMIN_RESET") == "1"
	if hash == "" || reset {
		user := strings.TrimSpace(os.Getenv("NEXTASSETS_ADMIN_USER"))
		if user == "" {
			user = node.GetSetting(db, keyUsername)
		}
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
			return nil, fmt.Errorf("NEXTASSETS_ADMIN_PASSWORD 至少需要 %d 个字符", MinPassword)
		}
		h, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		kv := map[string]string{
			keyUsername:   user,
			keyHash:       string(h),
			keyVersion:    strconv.Itoa(s.version + 1),
			keyMustChange: strconv.FormatBool(generated),
		}
		if err := node.SaveSettings(db, kv); err != nil {
			return nil, fmt.Errorf("初始化管理员失败: %w", err)
		}
		s.version++
		if generated {
			log.Printf("================================================================")
			log.Printf(" NextAssets 管理员账号已初始化")
			log.Printf("   用户名: %s", user)
			log.Printf("   初始密码: %s", pass)
			log.Printf(" 该密码只在本次日志中显示,首次登录后请立即修改。")
			log.Printf("================================================================")
		} else {
			log.Printf("NextAssets 管理员账号已初始化 (用户名: %s,密码来自 NEXTASSETS_ADMIN_PASSWORD)", user)
		}
	}
	s.username = node.GetSetting(db, keyUsername)
	return s, nil
}

// Username returns the admin username.
func (s *Service) Username() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.username
}

// MustChangePassword reports whether the admin still uses a generated password.
func (s *Service) MustChangePassword() bool {
	return node.GetSetting(s.db, keyMustChange) == "true"
}

// Login checks credentials and returns a signed session token.
func (s *Service) Login(clientKey, username, password string) (string, time.Time, error) {
	if s.locked(clientKey) {
		return "", time.Time{}, ErrLocked
	}
	hash := node.GetSetting(s.db, keyHash)
	userOK := username == s.Username()
	// Always run bcrypt so timing does not reveal whether the username exists.
	pwErr := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if !userOK || pwErr != nil {
		s.recordFail(clientKey)
		return "", time.Time{}, ErrBadCredentials
	}
	s.clearFails(clientKey)
	return s.issue(username)
}

func (s *Service) issue(username string) (string, time.Time, error) {
	s.mu.RLock()
	secret, ver := s.secret, s.version
	s.mu.RUnlock()
	exp := time.Now().Add(TokenTTL)
	claims := Claims{
		Username: username,
		Version:  ver,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   username,
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "nextassets",
		},
	}
	tok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(secret)
	return tok, exp, err
}

// Verify parses a session token.
func (s *Service) Verify(token string) (*Claims, error) {
	s.mu.RLock()
	secret, ver, user := s.secret, s.version, s.username
	s.mu.RUnlock()
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (interface{}, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, jwt.ErrSignatureInvalid
		}
		return secret, nil
	})
	if err != nil || !parsed.Valid {
		return nil, errors.New("会话无效或已过期")
	}
	if claims.Version != ver || claims.Username != user {
		return nil, errors.New("会话已失效,请重新登录")
	}
	return claims, nil
}

// ChangePassword verifies the old password, stores the new one and revokes
// every existing session. It returns a fresh token for the caller.
func (s *Service) ChangePassword(oldPw, newPw string) (string, time.Time, error) {
	if len(newPw) < MinPassword {
		return "", time.Time{}, fmt.Errorf("新密码至少 %d 个字符", MinPassword)
	}
	if oldPw == newPw {
		return "", time.Time{}, errors.New("新密码不能与旧密码相同")
	}
	hash := node.GetSetting(s.db, keyHash)
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(oldPw)) != nil {
		return "", time.Time{}, errors.New("当前密码不正确")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(newPw), bcrypt.DefaultCost)
	if err != nil {
		return "", time.Time{}, err
	}
	s.mu.Lock()
	s.version++
	ver := s.version
	s.mu.Unlock()
	if err := node.SaveSettings(s.db, map[string]string{
		keyHash:       string(h),
		keyVersion:    strconv.Itoa(ver),
		keyMustChange: "false",
	}); err != nil {
		return "", time.Time{}, err
	}
	return s.issue(s.Username())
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
