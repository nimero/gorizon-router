package domain_test

import (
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
