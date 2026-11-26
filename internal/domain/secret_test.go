package domain_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"gorizon-router/internal/domain"
)

func TestSecretNeverPrintsItsValue(t *testing.T) {
	secret := domain.Secret("sk-live-123")
	for _, rendered := range []string{
		fmt.Sprint(secret),
		fmt.Sprintf("%v", secret),
		fmt.Sprintf("%#v", secret),
		fmt.Sprintf("%+v", domain.ProviderKey{Name: "main", APIKey: secret}),
	} {
		if strings.Contains(rendered, "sk-live-123") {
			t.Errorf("rendered %q leaks the credential", rendered)
		}
	}
	if secret.Reveal() != "sk-live-123" {
		t.Errorf("Reveal = %q, want the credential", secret.Reveal())
	}
}

func TestSecretMarshalsAsAPlaceholder(t *testing.T) {
	encoded, err := json.Marshal(struct {
		Name string        `json:"name"`
		Key  domain.Secret `json:"key"`
	}{Name: "main", Key: domain.Secret("sk-live-123")})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if strings.Contains(string(encoded), "sk-live-123") || !strings.Contains(string(encoded), `"[redacted]"`) {
		t.Errorf("JSON = %s, want the placeholder", encoded)
	}
}
