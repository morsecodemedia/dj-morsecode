package remote

import (
	"testing"
	"time"
)

func TestProviderCooldownRemainingUsesSuppliedClock(t *testing.T) {
	scope := "fixture-cooldown-status"
	budget := &providerBudget{slots: make(chan struct{}, 1), until: time.Date(2026, 12, 27, 12, 5, 0, 0, time.UTC)}
	providerBudgets.Store(scope, budget)
	t.Cleanup(func() { providerBudgets.Delete(scope) })
	now := time.Date(2026, 12, 27, 12, 2, 0, 0, time.UTC)
	if got := ProviderCooldownRemaining(scope, now); got != 3*time.Minute {
		t.Fatalf("remaining = %s", got)
	}
	if got := ProviderCooldownRemaining(scope, now.Add(3*time.Minute)); got != 0 {
		t.Fatalf("expired remaining = %s", got)
	}
}
