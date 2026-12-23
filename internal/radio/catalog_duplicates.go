package radio

import (
	"fmt"
	"maps"
	"slices"
)

func (c *Catalog) PlanStationReconciliation(primary string, group []string) (Station, error) {
	visible := make(map[string]Station)
	for _, station := range c.Stations() {
		visible[station.ID] = station
	}
	next, ok := visible[primary]
	if !ok {
		return Station{}, fmt.Errorf("the chosen primary station is unavailable")
	}
	next.Aliases = slices.Clone(next.Aliases)
	next.BackupURLs = slices.Clone(next.BackupURLs)
	next.EndpointMetadata = maps.Clone(next.EndpointMetadata)
	if next.EndpointMetadata == nil {
		next.EndpointMetadata = make(map[string]EndpointMetadata)
	}
	seen := make(map[string]bool)
	for _, address := range next.Endpoints(StreamPreference{}) {
		if parsed, err := ParseStreamURL(address); err == nil {
			seen[parsed.String()] = true
		}
	}
	for _, id := range group {
		if id == primary {
			continue
		}
		station, ok := visible[id]
		if !ok {
			return Station{}, fmt.Errorf("station %q is unavailable; reopen duplicate review", id)
		}
		next.Aliases = append(next.Aliases, id)
		next.Aliases = append(next.Aliases, station.Aliases...)
		for _, address := range station.Endpoints(StreamPreference{}) {
			parsed, err := ParseStreamURL(address)
			if err != nil || seen[parsed.String()] {
				continue
			}
			seen[parsed.String()] = true
			next.BackupURLs = append(next.BackupURLs, address)
			if label, ok := station.EndpointMetadata[address]; ok {
				next.EndpointMetadata[address] = label
			}
		}
	}
	slices.Sort(next.Aliases)
	next.Aliases = slices.Compact(next.Aliases)
	return next, ValidateStation(next)
}

func (c *Catalog) ReconcileStations(primary string, group []string) error {
	next, err := c.PlanStationReconciliation(primary, group)
	if err != nil {
		return err
	}
	if err := c.patchStationRecord(primary, map[string]any{"aliases": next.Aliases, "backup_urls": next.BackupURLs, "endpoint_metadata": next.EndpointMetadata}); err != nil {
		return err
	}
	index := slices.IndexFunc(c.stations, func(s Station) bool { return s.ID == primary })
	c.stations[index] = next
	return nil
}
