package requestid_test

import (
	"testing"

	"gorizon-router/internal/requestid"
)

func TestNewIsAValidULIDLikeID(t *testing.T) {
	first := requestid.New()
	second := requestid.New()
	if len(first) != 26 {
		t.Fatalf("len = %d, want 26: %q", len(first), first)
	}
	if first == second {
		t.Errorf("two ids are equal: %q", first)
	}
	if !requestid.Valid(first) {
		t.Errorf("generated id is not valid: %q", first)
	}
	if requestid.Valid("bad id with spaces") {
		t.Error("space-containing id accepted")
	}
}

func TestResolveKeepsValidClientIDs(t *testing.T) {
	value := "client.request_1-abc"
	if got := requestid.Resolve(value); got != value {
		t.Errorf("Resolve = %q, want %q", got, value)
	}
	generated := requestid.Resolve("bad/header")
	if generated == "bad/header" || !requestid.Valid(generated) {
		t.Errorf("invalid header was not replaced: %q", generated)
	}
}
