package remote

import "time"

// ProviderCooldownRemaining reports active shared cooldown time for a provider.
func ProviderCooldownRemaining(scope string, now time.Time) time.Duration {
	value, ok := providerBudgets.Load(scope)
	if !ok {
		return 0
	}
	budget := value.(*providerBudget)
	budget.mu.Lock()
	defer budget.mu.Unlock()
	if !budget.until.After(now) {
		return 0
	}
	return budget.until.Sub(now)
}
