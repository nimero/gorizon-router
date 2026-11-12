package domain_test

import (
	"testing"
	"time"

	"gorizon-router/internal/domain"
)

func TestLimitRestsOnlyLiveKeys(t *testing.T) {
	until := time.Unix(1000, 0).UTC()

	active := domain.ProviderKey{Status: domain.KeyActive}
	active.Limit(until)
	if active.Status != domain.KeyCooldown || !active.CooldownUntil.Equal(until) {
		t.Errorf("active after Limit = %s until %v, want cooldown until %v", active.Status, active.CooldownUntil, until)
	}

	for _, status := range []domain.KeyStatus{domain.KeyExhausted, domain.KeyDisabled} {
		dead := domain.ProviderKey{Status: status}
		dead.Limit(until)
		if dead.Status != status {
			t.Errorf("%s after Limit = %s, want unchanged", status, dead.Status)
		}
	}
}

func TestLimitNeverShortensACooldown(t *testing.T) {
	until := time.Unix(1000, 0).UTC()
	k := domain.ProviderKey{Status: domain.KeyCooldown, CooldownUntil: until}

	k.Limit(until.Add(-time.Minute))
	if !k.CooldownUntil.Equal(until) {
		t.Errorf("cooldown until = %v, want %v kept", k.CooldownUntil, until)
	}

	k.Limit(until.Add(time.Minute))
	if !k.CooldownUntil.Equal(until.Add(time.Minute)) {
		t.Errorf("cooldown until = %v, want extended to %v", k.CooldownUntil, until.Add(time.Minute))
	}
}

func TestKillSparesDisabledKeys(t *testing.T) {
	active := domain.ProviderKey{Status: domain.KeyActive}
	active.Kill()
	if active.Status != domain.KeyExhausted {
		t.Errorf("active after Kill = %s, want exhausted", active.Status)
	}

	disabled := domain.ProviderKey{Status: domain.KeyDisabled}
	disabled.Kill()
	if disabled.Status != domain.KeyDisabled {
		t.Errorf("disabled after Kill = %s, want disabled", disabled.Status)
	}
}

func TestThawRestoresKeyOnlyAfterItsCooldown(t *testing.T) {
	until := time.Unix(1000, 0).UTC()
	k := domain.ProviderKey{Status: domain.KeyCooldown, CooldownUntil: until}

	k.Thaw(until.Add(-time.Second))
	if k.Status != domain.KeyCooldown {
		t.Errorf("status before window end = %s, want cooldown", k.Status)
	}

	k.Thaw(until)
	if k.Status != domain.KeyActive {
		t.Errorf("status at window end = %s, want active", k.Status)
	}
}
