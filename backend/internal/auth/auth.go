package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/qingfang/go-job/backend/internal/model"
)

const (
	DefaultTokenTTL            = 8 * time.Hour
	LegacyCookieName           = "xxl_job_login_token"
	LegacyRememberCookieMaxAge = 2147483647
)

type Claims struct {
	UserID     int64  `json:"userId,omitempty"`
	Username   string `json:"username"`
	Role       int    `json:"role"`
	Permission string `json:"permission"`
	CSRFToken  string `json:"csrfToken"`
	jwt.RegisteredClaims
}

func VerifyPassword(hash, password string) bool {
	hash = strings.TrimSpace(hash)
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil {
		return true
	}
	if !isSHA256Hex(hash) {
		return false
	}
	sum := sha256.Sum256([]byte(password))
	expected := hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(hash)), []byte(expected)) == 1
}

func IssueToken(user model.User, secret string) (string, error) {
	return IssueTokenWithTTL(user, secret, DefaultTokenTTL)
}

func IssueTokenWithTTL(user model.User, secret string, ttl time.Duration) (string, error) {
	if ttl <= 0 {
		ttl = DefaultTokenTTL
	}
	csrfToken, err := NewCSRFToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	claims := Claims{
		UserID:     user.ID,
		Username:   user.Username,
		Role:       user.Role,
		Permission: user.Permission,
		CSRFToken:  csrfToken,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

type LegacyLoginToken struct {
	UserID     string `json:"userId"`
	ExpireTime int64  `json:"expireTime"`
	Signature  string `json:"signature"`
}

func NewLegacySignature() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:]), nil
}

func IssueLegacyToken(userID int64, signature string) (string, error) {
	if userID <= 0 || strings.TrimSpace(signature) == "" {
		return "", fmt.Errorf("invalid legacy login token")
	}
	payload := LegacyLoginToken{
		UserID:     strconv.FormatInt(userID, 10),
		ExpireTime: 0,
		Signature:  signature,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func ParseLegacyToken(token string) (int64, string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, "", errors.New("empty legacy login token")
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(token)
	}
	if err != nil {
		return 0, "", err
	}
	var payload LegacyLoginToken
	if err := json.Unmarshal(raw, &payload); err != nil {
		return 0, "", err
	}
	userID, err := strconv.ParseInt(strings.TrimSpace(payload.UserID), 10, 64)
	if err != nil || userID <= 0 || strings.TrimSpace(payload.Signature) == "" {
		return 0, "", errors.New("invalid legacy login token")
	}
	return userID, payload.Signature, nil
}

func isSHA256Hex(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func NewCSRFToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func ParseToken(token, secret string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(_ *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
