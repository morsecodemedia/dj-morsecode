package main

import (
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

// endpointRecoveryPreference enables temporary preference for a historically
// proven backup endpoint. Disabled by default for each station.
type endpointRecoveryPreference struct {
	Enabled bool `json:"enabled,omitempty"`
}

const (
	endpointRecoveryWindow          = 30 * time.Minute
	endpointRecoveryCooldown        = 10 * time.Minute
	endpointRecoveryPrimaryFailures = 3
	endpointRecoveryBackupStarts    = 2
)

// preferredRecoveryEndpoints returns a temporary order derived from confirmed
// default endpoints and recent observations. Explicit user endpoint preference
// wins; the returned slice never mutates the station or its saved endpoint order.

func preferredRecoveryEndpoints(
	stationID string, defaults []string, explicitPreference string, enabled bool, outcomes []observation.EndpointOutcome, now time.Time,
) []string {
	result := slices.Clone(defaults)
	if explicitPreference != "" {
		if index := slices.Index(result, explicitPreference); index > 0 {
			copy(result[1:index+1], result[:index])
			result[0] = explicitPreference
		}
		return result
	}
	if !enabled || len(result) < 2 {
		return result
	}
	primaryFailures := 0
	primaryLastFailure, primaryLastStart := time.Time{}, time.Time{}
	backupStarts := make(map[string]int)
	backupLastStart := make(map[string]time.Time)
	for _, outcome := range outcomes {
		age := now.Sub(outcome.At)
		if outcome.StationID != stationID || age < 0 || age > endpointRecoveryWindow {
			continue
		}
		if outcome.Address == result[0] {
			if outcome.Status == "playing" {
				if outcome.At.After(primaryLastStart) {
					primaryLastStart = outcome.At
				}
			} else if !strings.HasSuffix(outcome.Status, " requested") {
				primaryFailures++
				if outcome.At.After(primaryLastFailure) {
					primaryLastFailure = outcome.At
				}
			}
		} else if outcome.Status == "playing" && slices.Contains(result[1:], outcome.Address) {
			backupStarts[outcome.Address]++
			if outcome.At.After(backupLastStart[outcome.Address]) {
				backupLastStart[outcome.Address] = outcome.At
			}
		}
	}
	if primaryFailures < endpointRecoveryPrimaryFailures || !primaryLastFailure.After(primaryLastStart) || now.Sub(primaryLastFailure) > endpointRecoveryCooldown {
		return result
	}
	index := 0
	for i, address := range result[1:] {
		if backupStarts[address] >= endpointRecoveryBackupStarts && backupLastStart[address].After(backupLastStart[result[index]]) {
			index = i + 1
		}
	}
	if index > 0 {
		chosen := result[index]
		copy(result[1:index+1], result[:index])
		result[0] = chosen
	}
	return result
}
