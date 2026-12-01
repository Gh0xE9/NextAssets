package mcptoken

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"gorm.io/gorm"
)

const (
	// TokenPrefix is the public prefix of every issued personal access token.
	TokenPrefix = "na_mcp_"
	// prefixLen is TokenPrefix plus 8 hex characters, used for lookup.
	visiblePrefixLen = len(TokenPrefix) + 8
	secretBytes      = 32
)

var (
	ErrInvalidToken = errors.New("The MCP token is invalid or has been revoked")
	ErrExpired      = errors.New("The MCP token has expired")
	ErrDisabled     = errors.New("This account is disabled")
	ErrNotFound     = errors.New("Token not found")
)

// Token is a personal access token used by MCP clients. Only the SHA-256
// hash is stored; the raw value is shown once at creation.
type Token struct {
	ID          uint       `json:"id" gorm:"primaryKey"`
	UserID      uint       `json:"user_id" gorm:"index;not null"`
	Name        string     `json:"name" gorm:"size:100;not null"`
	TokenPrefix string     `json:"token_prefix" gorm:"size:24;index;not null"`
	Hash        string     `json:"-" gorm:"size:64;uniqueIndex;not null"`
	ExpiresAt   *time.Time `json:"expires_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (Token) TableName() string { return "mcp_tokens" }

// Public is the JSON shape returned after the raw token has been shown.
type Public struct {
	ID          uint       `json:"id"`
	UserID      uint       `json:"user_id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"token_prefix"`
	ExpiresAt   *time.Time `json:"expires_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	Revoked     bool       `json:"revoked"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (t Token) Public() Public {
	return Public{
		ID: t.ID, UserID: t.UserID, Name: t.Name, TokenPrefix: t.TokenPrefix,
		ExpiresAt: t.ExpiresAt, LastUsedAt: t.LastUsedAt,
		Revoked: t.RevokedAt != nil, CreatedAt: t.CreatedAt,
	}
}

// Created is returned once when a token is issued and includes the raw value.
type Created struct {
	Public
	Token string `json:"token"`
}

type Service struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Service { return &Service{db: db} }

func Ensure(db *gorm.DB) error {
	return db.AutoMigrate(&Token{})
}

func Init(db *gorm.DB) (*Service, error) {
	if err := Ensure(db); err != nil {
		return nil, fmt.Errorf("failed to migrate mcp_tokens: %w", err)
	}
	return New(db), nil
}

type CreateInput struct {
	Name          string
	ExpiresInDays int
}

func (s *Service) Create(userID uint, in CreateInput) (*Created, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "MCP token"
	}
	if len(name) > 100 {
		return nil, fmt.Errorf("name must be at most 100 characters")
	}
	raw, err := newRawToken()
	if err != nil {
		return nil, err
	}
	t := Token{
		UserID:      userID,
		Name:        name,
		TokenPrefix: raw[:visiblePrefixLen],
		Hash:        hashToken(raw),
	}
	if in.ExpiresInDays > 0 {
		exp := time.Now().Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour)
		t.ExpiresAt = &exp
	}
	if err := s.db.Create(&t).Error; err != nil {
		return nil, err
	}
	return &Created{Public: t.Public(), Token: raw}, nil
}

func (s *Service) List(userID uint) ([]Public, error) {
	var rows []Token
	if err := s.db.Where("user_id = ?", userID).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]Public, 0, len(rows))
	for _, t := range rows {
		out = append(out, t.Public())
	}
	return out, nil
}

func (s *Service) Revoke(userID, tokenID uint) error {
	var t Token
	if err := s.db.Where("id = ? AND user_id = ?", tokenID, userID).First(&t).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	if t.RevokedAt != nil {
		return nil
	}
	now := time.Now()
	return s.db.Model(&t).Update("revoked_at", now).Error
}

// Verify checks a raw personal access token and returns the owning user.
// The raw token is never stored or returned.
func (s *Service) Verify(raw string) (*auth.User, *Token, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, TokenPrefix) || len(raw) < visiblePrefixLen+8 {
		return nil, nil, ErrInvalidToken
	}
	prefix := raw[:visiblePrefixLen]
	sum := hashToken(raw)
	var rows []Token
	if err := s.db.Where("token_prefix = ? AND revoked_at IS NULL", prefix).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	var matched *Token
	for i := range rows {
		if subtle.ConstantTimeCompare([]byte(rows[i].Hash), []byte(sum)) == 1 {
			matched = &rows[i]
			break
		}
	}
	if matched == nil {
		return nil, nil, ErrInvalidToken
	}
	if matched.ExpiresAt != nil && time.Now().After(*matched.ExpiresAt) {
		return nil, nil, ErrExpired
	}
	var u auth.User
	if err := s.db.Preload("Projects").First(&u, matched.UserID).Error; err != nil {
		return nil, nil, ErrInvalidToken
	}
	if !u.Enabled {
		return nil, nil, ErrDisabled
	}
	now := time.Now()
	// Best-effort last-used stamp; ignore errors so a read is never blocked.
	_ = s.db.Model(matched).Update("last_used_at", now).Error
	matched.LastUsedAt = &now
	return &u, matched, nil
}

func newRawToken() (string, error) {
	b := make([]byte, secretBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return TokenPrefix + hex.EncodeToString(b), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
