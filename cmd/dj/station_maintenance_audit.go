package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net/url"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const stationMaintenanceAuditFile = "station-maintenance-audit.json"
const stationAuditBatchSize = 12

type maintenanceEndpointState struct {
	Checked, Next time.Time
	Failures      int
	RedirectHost  string
}

type maintenanceEndpoint struct {
	stationID, address, key string
	number                  int
}

func runStationMaintenanceAudit(ctx context.Context, out io.Writer, now time.Time) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	return auditDueStationEndpoints(ctx, catalog.Stations(), out, now, func(ctx context.Context, address string) (stationProbe, error) {
		return probeStationStreamContext(ctx, remote.Client(stationProbeTimeout, address), address)
	})
}

func auditDueStationEndpoints(ctx context.Context, stations []radio.Station, out io.Writer, now time.Time, probe func(context.Context, string) (stationProbe, error)) error {
	path, err := appConfigPath(stationMaintenanceAuditFile)
	if err != nil {
		return err
	}
	// A scheduler running this command concurrently must never probe the
	// same batch or overwrite state from another invocation.
	return tryStateLock(path, func() error {
		baseline, err := readOptionalJSON[map[string]maintenanceEndpointState](path)
		if err != nil {
			return err
		}
		state := make(map[string]maintenanceEndpointState)
		var due []maintenanceEndpoint
		for _, station := range stations {
			for i, address := range station.Endpoints(radio.StreamPreference{}) {
				key := radioEndpointKey(station.ID, address)
				last := baseline[key]
				if !last.Checked.IsZero() {
					state[key] = last
				}
				if !now.Before(last.Next) {
					due = append(due, maintenanceEndpoint{station.ID, address, key, i + 1})
				}
			}
		}
		slices.SortFunc(due, func(a, b maintenanceEndpoint) int {
			return cmp.Or(state[a.key].Checked.Compare(state[b.key].Checked), cmp.Compare(a.stationID, b.stationID), cmp.Compare(a.number, b.number))
		})
		var changes []string
		checked := 0
		for _, endpoint := range due[:min(stationAuditBatchSize, len(due))] {
			if ctx.Err() != nil {
				break
			}
			result, err := probe(ctx, endpoint.address)
			if ctx.Err() != nil {
				break
			}
			checked++
			prior := state[endpoint.key]
			next := maintenanceEndpointState{Checked: now, Next: now.Add(24 * time.Hour)}
			if err != nil {
				next.Failures = min(6, prior.Failures+1)
				next.Next = now.Add(min(24*time.Hour, time.Hour<<(next.Failures-1)))
				next.RedirectHost = prior.RedirectHost
				if prior.Failures == 0 {
					changes = append(changes, fmt.Sprintf("%q endpoint %d · newly unreachable", endpoint.stationID, endpoint.number))
				}
			} else {
				if prior.Failures > 0 {
					changes = append(changes, fmt.Sprintf("%q endpoint %d · recovered", endpoint.stationID, endpoint.number))
				}
				if result.PermanentRedirect {
					if final, err := url.Parse(result.FinalURL); err == nil {
						next.RedirectHost = final.Hostname()
					}
					if next.RedirectHost != "" && next.RedirectHost != prior.RedirectHost {
						changes = append(changes, fmt.Sprintf("%q endpoint %d · permanent redirect to %q · review catalog", endpoint.stationID, endpoint.number, next.RedirectHost))
					}
				}
			}
			state[endpoint.key] = next
		}
		if checked > 0 {
			if err := saveStateJSON(path, state); err != nil {
				return err
			}
		}
		for _, change := range changes {
			if _, err := fmt.Fprintln(out, change); err != nil {
				return err
			}
		}
		_, err = fmt.Fprintf(out, "Checked %d of %d due endpoints.\n", checked, len(due))
		return err
	})
}
