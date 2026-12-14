package common

import (
	"testing"
)

func TestPasswordHashAndLegacyCompatibility(t *testing.T) {
	hashed, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !IsPasswordHashed(hashed) {
		t.Fatalf("expected bcrypt hash prefix, got %q", hashed)
	}
	if ok, upgrade := VerifyPassword(hashed, "secret123"); !ok || upgrade {
		t.Fatalf("expected bcrypt verify match without upgrade, got ok=%v upgrade=%v", ok, upgrade)
	}
	if ok, _ := VerifyPassword(hashed, "wrong"); ok {
		t.Fatal("wrong password must not match bcrypt hash")
	}

	// Legacy plaintext password compatibility
	if ok, upgrade := VerifyPassword("123456", "123456"); !ok || !upgrade {
		t.Fatalf("expected legacy plaintext match with upgrade=true, got ok=%v upgrade=%v", ok, upgrade)
	}
	if ok, _ := VerifyPassword("123456", "654321"); ok {
		t.Fatal("wrong password must not match legacy plaintext")
	}
}

func TestValidateUsernameAndInviteCode(t *testing.T) {
	for _, valid := range []string{"ab", "alice_01", "user-name.2"} {
		if err := ValidateUsername(valid); err != nil {
			t.Errorf("ValidateUsername(%q) unexpected error: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "a", "_bad", "bad space", "中文用户名"} {
		if err := ValidateUsername(invalid); err == nil {
			t.Errorf("ValidateUsername(%q) expected error, got nil", invalid)
		}
	}
	if got := NormalizeInviteCode("  ab-12  "); got != "AB-12" {
		t.Fatalf("NormalizeInviteCode = %q, want AB-12", got)
	}
	if err := ValidateCustomInviteCode("vip_2026"); err != nil {
		t.Fatalf("expected valid custom invite code, got %v", err)
	}
	if err := ValidateCustomInviteCode("ab"); err == nil {
		t.Fatal("expected short custom invite code to fail")
	}
}
