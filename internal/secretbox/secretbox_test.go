package secretbox_test

import (
	"strings"
	"testing"

	"gorizon-router/internal/secretbox"
)

const testKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestSealOpenRoundTrip(t *testing.T) {
	box, err := secretbox.New(testKey)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	sealed, err := box.Seal("sk-provider-secret")
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if !strings.HasPrefix(sealed, secretbox.Prefix) {
		t.Errorf("sealed = %q, want the %q prefix", sealed, secretbox.Prefix)
	}
	if strings.Contains(sealed, "sk-provider-secret") {
		t.Error("sealed value contains the plaintext")
	}
	opened, err := box.Open(sealed)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if opened != "sk-provider-secret" {
		t.Errorf("opened = %q", opened)
	}
}

func TestSealUsesAFreshNonce(t *testing.T) {
	box, _ := secretbox.New(testKey)
	first, _ := box.Seal("same")
	second, _ := box.Seal("same")
	if first == second {
		t.Error("two seals of the same value produced one ciphertext")
	}
}

func TestOpenRejectsAnotherKey(t *testing.T) {
	box, _ := secretbox.New(testKey)
	sealed, _ := box.Seal("secret")
	other, err := secretbox.New(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := other.Open(sealed); err == nil {
		t.Fatal("a different key opened the ciphertext")
	}
}

func TestOpenPassesLegacyPlaintext(t *testing.T) {
	box, _ := secretbox.New(testKey)
	opened, err := box.Open("plain-before-upgrade")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if opened != "plain-before-upgrade" {
		t.Errorf("opened = %q", opened)
	}
}

func TestNewRejectsMissingAndShortKeys(t *testing.T) {
	if _, err := secretbox.New(""); err == nil {
		t.Error("empty key was accepted")
	}
	if _, err := secretbox.New("too-short"); err == nil {
		t.Error("short key was accepted")
	}
}

func TestNewAcceptsAPassphrase(t *testing.T) {
	box, err := secretbox.New("a long passphrase that is definitely over 32 chars")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	sealed, _ := box.Seal("x")
	if _, err := box.Open(sealed); err != nil {
		t.Errorf("Open: %v", err)
	}
}
