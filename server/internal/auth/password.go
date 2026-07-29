package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/crypto/argon2"
)

const (
	passwordMinLength = 8
	passwordMaxLength = 128
	argonTime         = 2
	argonMemory       = 64 * 1024
	argonThreads      = 2
	argonKeyLength    = 32
	argonSaltLength   = 16
)

var (
	ErrInvalidPhone    = errors.New("phone must be a valid international number")
	ErrInvalidPassword = fmt.Errorf("password must be between %d and %d characters", passwordMinLength, passwordMaxLength)
)

// NormalizePhone stores phone numbers in an E.164-like form. Mainland China
// mobile numbers can be entered without a country code; other numbers must
// include an international prefix.
func NormalizePhone(input string) (string, error) {
	var b strings.Builder
	for i, r := range strings.TrimSpace(input) {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
			continue
		}
		if r == '+' && i == 0 {
			b.WriteRune(r)
			continue
		}
		switch r {
		case ' ', '-', '(', ')':
			continue
		default:
			return "", ErrInvalidPhone
		}
	}

	phone := b.String()
	if strings.HasPrefix(phone, "00") {
		phone = "+" + phone[2:]
	}
	if len(phone) == 11 && strings.HasPrefix(phone, "1") {
		phone = "+86" + phone
	}
	if !strings.HasPrefix(phone, "+") {
		return "", ErrInvalidPhone
	}

	digits := phone[1:]
	if len(digits) < 8 || len(digits) > 15 || strings.HasPrefix(digits, "0") {
		return "", ErrInvalidPhone
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return "", ErrInvalidPhone
		}
	}
	return phone, nil
}

func HashPassword(password string) (string, error) {
	if len([]rune(password)) < passwordMinLength || len([]rune(password)) > passwordMaxLength {
		return "", ErrInvalidPassword
	}

	salt := make([]byte, argonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLength)
	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}

	var memory uint32
	var timeCost uint32
	var threads64 uint64
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return false
	}
	if _, err := fmt.Sscanf(params[0], "m=%d", &memory); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(params[1], "t=%d", &timeCost); err != nil {
		return false
	}
	threadText := strings.TrimPrefix(params[2], "p=")
	var err error
	threads64, err = strconv.ParseUint(threadText, 10, 8)
	if err != nil ||
		memory < 8*1024 || memory > 128*1024 ||
		timeCost == 0 || timeCost > 4 ||
		threads64 == 0 || threads64 > 8 {
		return false
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) == 0 || len(expected) > 64 {
		return false
	}

	actual := argon2.IDKey([]byte(password), salt, timeCost, memory, uint8(threads64), uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
