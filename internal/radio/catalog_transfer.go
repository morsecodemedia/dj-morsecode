package radio

import (
	"encoding/json"
	"fmt"
	"slices"
)

func (c *Catalog) ManagedStations() []Station {
	var stations []Station
	for _, raw := range c.overrides {
		var record struct{ ID string }
		if err := json.Unmarshal(raw, &record); err != nil {
			continue
		}
		if i := slices.IndexFunc(c.stations, func(station Station) bool { return station.ID == record.ID }); i >= 0 {
			stations = append(stations, c.stations[i])
		}
	}
	return stations
}

func (c *Catalog) MergeStations(upserts []Station) error {
	changes := make(map[string]Station, len(upserts))
	streams := make(map[string][]string)
	for _, station := range c.stations {
		parsed, _ := ParseStreamURL(station.StreamURL)
		if parsed != nil {
			streams[parsed.String()] = append(streams[parsed.String()], station.ID)
		}
	}
	records := make([]json.RawMessage, 0, len(c.overrides)+len(upserts))
	for _, station := range upserts {
		if err := ValidateStation(station); err != nil {
			return err
		}
		parsed, _ := ParseStreamURL(station.StreamURL)
		if _, exists := changes[station.ID]; exists {
			return fmt.Errorf("duplicate station ID %q", station.ID)
		}
		if slices.ContainsFunc(streams[parsed.String()], func(id string) bool { return id != station.ID }) {
			return fmt.Errorf("station %q shares an existing primary stream", station.ID)
		}
		streams[parsed.String()] = append(streams[parsed.String()], station.ID)
		changes[station.ID] = station
	}
	for _, raw := range c.overrides {
		var record struct{ ID string }
		if err := json.Unmarshal(raw, &record); err != nil {
			return err
		}
		if _, replacing := changes[record.ID]; !replacing {
			records = append(records, raw)
		}
	}
	for _, station := range upserts {
		// Explicit zero values let a full snapshot clear fields inherited from a built-in station.
		record := map[string]any{
			"aliases": station.Aliases, "id": station.ID, "name": station.Name, "stream_url": station.StreamURL,
			"homepage": station.Homepage, "genre": station.Genre, "tags": station.Tags,
			"moods": station.Moods, "contexts": station.Contexts, "energy": station.Energy,
			"backup_urls": station.BackupURLs, "endpoint_metadata": station.EndpointMetadata,
			"feed_item_id": station.FeedItemID, "imported_from": station.ImportedFrom,
			"classification_evidence": station.ClassificationEvidence,
		}
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		records = append(records, data)
	}
	if err := c.saveRecords(records); err != nil {
		return err
	}
	for _, station := range upserts {
		if i := slices.IndexFunc(c.stations, func(other Station) bool { return other.ID == station.ID }); i >= 0 {
			c.stations[i] = station
		} else {
			c.stations = append(c.stations, station)
		}
	}
	return nil
}
