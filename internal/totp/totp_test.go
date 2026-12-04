package totp_test

import (
	"strings"
	"testing"
	"time"

	"gorizon-router/internal/totp"
)

// The key of the RFC 6238 SHA-1 test vectors, "12345678901234567890".
const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestCodeMatchesRFCVectors(t *testing.T) {
	for unix, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471",
		1234567890: "005924", 2000000000: "279037",
	} {
		got, err := totp.Code(rfcSecret, totp.Step(time.Unix(unix, 0)))
		if err != nil {
			t.Fatalf("code at %d: %v", unix, err)
		}
		if got != want {
			t.Errorf("code at %d = %s, want %s", unix, got, want)
		}
	}
}

func TestMatchAcceptsOneStepOfDriftAndRefusesReplay(t *testing.T) {
	now := time.Unix(1111111111, 0)
	current := totp.Step(now)
	for offset, want := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		code, err := totp.Code(rfcSecret, current+offset)
		if err != nil {
			t.Fatalf("code: %v", err)
		}
		if _, ok := totp.Match(rfcSecret, code, now, 0); ok != want {
			t.Errorf("offset %d accepted = %v, want %v", offset, ok, want)
		}
	}
	code, err := totp.Code(rfcSecret, current)
	if err != nil {
		t.Fatalf("code: %v", err)
	}
	if _, ok := totp.Match(rfcSecret, code, now, current); ok {
		t.Error("a used step was accepted again")
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, hashes, err := totp.NewRecoveryCodes(10)
	if err != nil {
		t.Fatalf("recovery codes: %v", err)
	}
	if len(codes) != 10 || len(hashes) != 10 {
		t.Fatalf("got %d codes and %d hashes", len(codes), len(hashes))
	}
	typed := " " + strings.ToUpper(strings.ReplaceAll(codes[3], "-", " "))
	if index, ok := totp.MatchRecovery(hashes, typed); !ok || index != 3 {
		t.Errorf("match %q = %d, %v", typed, index, ok)
	}
	if _, ok := totp.MatchRecovery(hashes, "aaaaa-aaaaa"); ok {
		t.Error("an unknown code matched")
	}
}
