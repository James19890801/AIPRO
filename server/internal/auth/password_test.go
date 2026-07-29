package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "china mobile", input: "138 0013 8000", want: "+8613800138000"},
		{name: "international", input: "+1 (415) 555-2671", want: "+14155552671"},
		{name: "double zero prefix", input: "0086-13800138000", want: "+8613800138000"},
		{name: "missing prefix", input: "4155552671", wantErr: true},
		{name: "letters", input: "+86abc", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizePhone(tt.input)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidPhone) {
					t.Fatalf("NormalizePhone() error = %v, want ErrInvalidPhone", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizePhone() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("NormalizePhone() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPasswordRoundTrip(t *testing.T) {
	encoded, err := HashPassword("AIPRO-test-123")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$") {
		t.Fatalf("HashPassword() = %q, want argon2id encoding", encoded)
	}
	if !VerifyPassword(encoded, "AIPRO-test-123") {
		t.Fatal("VerifyPassword() rejected the correct password")
	}
	if VerifyPassword(encoded, "wrong-password") {
		t.Fatal("VerifyPassword() accepted an incorrect password")
	}
}

func TestHashPasswordRejectsShortPassword(t *testing.T) {
	if _, err := HashPassword("short"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("HashPassword() error = %v, want ErrInvalidPassword", err)
	}
}
