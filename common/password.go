package common

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"math/big"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const inviteCodeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,31}$`)
var inviteCodePattern = regexp.MustCompile(`^[A-Z0-9_-]{4,32}$`)

// IsPasswordHashed reports whether stored looks like a bcrypt hash.
func IsPasswordHashed(stored string) bool {
	return strings.HasPrefix(stored, "$2a$") || strings.HasPrefix(stored, "$2b$") || strings.HasPrefix(stored, "$2y$")
}

// HashPassword hashes a plaintext password with bcrypt.
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errors.New("密码不能为空")
	}
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// VerifyPassword checks candidate against stored (either bcrypt hash or legacy plaintext).
// needsUpgrade is true when a legacy plaintext password matched and should be upgraded to bcrypt.
func VerifyPassword(stored, candidate string) (matched bool, needsUpgrade bool) {
	if stored == "" || candidate == "" {
		return false, false
	}
	if IsPasswordHashed(stored) {
		return bcrypt.CompareHashAndPassword([]byte(stored), []byte(candidate)) == nil, false
	}
	if subtle.ConstantTimeCompare([]byte(stored), []byte(candidate)) == 1 {
		return true, true
	}
	return false, false
}

// GenerateRandomCode generates a cryptographically random uppercase invite code.
func GenerateRandomCode(length int) (string, error) {
	if length <= 0 {
		length = 8
	}
	maxIdx := big.NewInt(int64(len(inviteCodeAlphabet)))
	var sb strings.Builder
	sb.Grow(length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, maxIdx)
		if err != nil {
			return "", err
		}
		sb.WriteByte(inviteCodeAlphabet[n.Int64()])
	}
	return sb.String(), nil
}

// NormalizeInviteCode trims whitespace and converts an invite code to uppercase.
func NormalizeInviteCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// ValidateUsername checks whether username is valid for registration or creation.
func ValidateUsername(username string) error {
	username = strings.TrimSpace(username)
	if len(username) < 2 || len(username) > 32 {
		return errors.New("用户名长度需在 2 到 32 个字符之间")
	}
	if !usernamePattern.MatchString(username) {
		return errors.New("用户名仅支持字母、数字、下划线、点或连字符，且需以字母或数字开头")
	}
	return nil
}

// ValidateCustomInviteCode checks whether a custom invite code is valid.
func ValidateCustomInviteCode(code string) error {
	normalized := NormalizeInviteCode(code)
	if !inviteCodePattern.MatchString(normalized) {
		return errors.New("自定义邀请码长度需为 4-32 位，仅支持字母、数字、下划线或连字符")
	}
	return nil
}
