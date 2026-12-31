package radio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var catalogID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

type Catalog struct {
	path      string
	original  []byte
	overrides []json.RawMessage
	stations  []Station
}

func OpenUserCatalog() (*Catalog, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return LoadBuiltinCatalog(filepath.Join(dir, "dj-morsecode", "stations.json"))
}

func LoadBuiltinCatalog(path string) (*Catalog, error) {
	return LoadCatalog(path, builtinStations)
}

func LoadCatalog(path string, builtins []Station) (*Catalog, error) {
	c := &Catalog{path: path, stations: slices.Clone(builtins)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeCatalog(path, builtins, data)
}

func decodeCatalog(path string, builtins []Station, data []byte) (*Catalog, error) {
	c := &Catalog{path: path, stations: slices.Clone(builtins), original: data}
	if len(data) == 0 {
		return c, nil
	}
	if err := json.Unmarshal(data, &c.overrides); err != nil {
		return nil, fmt.Errorf("read station catalog %s: %w", path, err)
	}

	seen := make(map[string]bool)
	for _, record := range c.overrides {
		var key struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(record, &key); err != nil {
			return nil, fmt.Errorf("read station ID: %w", err)
		}
		if seen[key.ID] {
			return nil, fmt.Errorf("duplicate station ID %q", key.ID)
		}
		seen[key.ID] = true
		index := slices.IndexFunc(c.stations, func(station Station) bool { return station.ID == key.ID })
		var station Station
		if index >= 0 {
			station = c.stations[index]
			station.Tags = slices.Clone(station.Tags)
			station.Aliases = slices.Clone(station.Aliases)
			station.Moods = slices.Clone(station.Moods)
			station.Contexts = slices.Clone(station.Contexts)
			station.BackupURLs = slices.Clone(station.BackupURLs)
			station.EndpointMetadata = maps.Clone(station.EndpointMetadata)
			station.ClassificationEvidence = maps.Clone(station.ClassificationEvidence)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(record, &fields); err != nil {
			return nil, err
		}
		if _, supplied := fields["classification_evidence"]; supplied {
			station.ClassificationEvidence = nil
		}
		decoder := json.NewDecoder(bytes.NewReader(record))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&station); err != nil {
			return nil, fmt.Errorf("read station %q: %w", key.ID, err)
		}
		if err := ValidateStation(station); err != nil {
			return nil, err
		}
		if index >= 0 {
			c.stations[index] = station
		} else {
			c.stations = append(c.stations, station)
		}
	}
	return c, nil
}

func (c *Catalog) Stations() []Station {
	aliases := make(map[string]bool)
	for _, station := range c.stations {
		for _, id := range station.Aliases {
			aliases[id] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(c.stations), func(station Station) bool { return aliases[station.ID] })
}

func (c *Catalog) Path() string {
	return c.path
}

func ParseStreamURL(value string) (*url.URL, error) {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("expected an HTTP or HTTPS stream URL")
	}
	parsed.Fragment = ""
	parsed.Host = strings.ToLower(parsed.Host)
	return parsed, nil
}

func ValidateStation(station Station) error {
	if !catalogID.MatchString(station.ID) {
		return fmt.Errorf("invalid station ID %q", station.ID)
	}
	for _, alias := range station.Aliases {
		if alias == station.ID || !catalogID.MatchString(alias) {
			return fmt.Errorf("invalid alias %q for station %q", alias, station.ID)
		}
	}
	if strings.TrimSpace(station.Name) == "" || strings.ContainsFunc(station.Name, unicode.IsControl) {
		return fmt.Errorf("station %q needs a name", station.ID)
	}
	if station.ScheduleURL != "" {
		url, err := ParseStreamURL(station.ScheduleURL)
		if err != nil || url.User != nil {
			return fmt.Errorf("station %q has an invalid publisher schedule URL", station.ID)
		}
	}
	if _, err := ParseStreamURL(station.StreamURL); err != nil {
		return fmt.Errorf("station %q: %w", station.ID, err)
	}
	for _, backup := range station.BackupURLs {
		if _, err := ParseStreamURL(backup); err != nil {
			return fmt.Errorf("station %q backup: %w", station.ID, err)
		}
	}
	for address, label := range station.EndpointMetadata {
		if _, err := ParseStreamURL(address); err != nil {
			return fmt.Errorf("station %q endpoint metadata: %w", station.ID, err)
		}
		if label.BitrateKbps < 0 || strings.ContainsFunc(label.Codec, unicode.IsControl) {
			return fmt.Errorf("station %q has invalid endpoint metadata", station.ID)
		}
	}
	if station.Language != "" && StationLanguage(station.Language) != station.Language {
		return fmt.Errorf("station %q: invalid canonical language tag", station.ID)
	}
	if station.Region != "" && StationRegion(station.Region) != station.Region {
		return fmt.Errorf("station %q: invalid country code", station.ID)
	}
	if station.Energy < 0 || station.Energy > 5 {
		return fmt.Errorf("station %q: energy must be between 0 and 5", station.ID)
	}
	return nil
}

func (c *Catalog) Add(stations []Station) error {
	if len(stations) == 0 {
		return nil
	}
	records := slices.Clone(c.overrides)
	ids := make(map[string]bool)
	streams := make(map[string]bool)
	for _, station := range c.stations {
		ids[station.ID] = true
		if parsed, err := ParseStreamURL(station.StreamURL); err == nil {
			streams[parsed.String()] = true
		}
	}
	for _, station := range stations {
		if err := ValidateStation(station); err != nil {
			return err
		}
		parsed, _ := ParseStreamURL(station.StreamURL)
		if ids[station.ID] || streams[parsed.String()] {
			return fmt.Errorf("station %q duplicates an existing ID or stream", station.ID)
		}
		ids[station.ID] = true
		streams[parsed.String()] = true
		data, err := json.Marshal(station)
		if err != nil {
			return err
		}
		records = append(records, data)
	}

	if err := c.saveRecords(records); err != nil {
		return err
	}
	c.stations = append(c.stations, stations...)
	return nil
}

// ReplaceStationStream changes only the primary URL, preserving catalog identity and override fields.
func (c *Catalog) ReplaceStationStream(id, address string) error {
	return c.replaceStationStream(id, address, false)
}

func (c *Catalog) PromoteStationBackup(id, address string) error {
	return c.replaceStationStream(id, address, true)
}

func (c *Catalog) replaceStationStream(id, address string, promote bool) error {
	parsed, err := ParseStreamURL(address)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(c.stations, func(station Station) bool { return station.ID == id })
	if index < 0 {
		return fmt.Errorf("unknown station ID %q", id)
	}
	fields := map[string]any{"stream_url": parsed.String()}
	var backups []string
	if promote {
		station := c.stations[index]
		if !slices.Contains(station.BackupURLs, parsed.String()) || parsed.String() == station.StreamURL {
			return fmt.Errorf("the selected URL is no longer a backup")
		}
		backups = []string{station.StreamURL}
		for _, backup := range station.BackupURLs {
			if backup != parsed.String() && !slices.Contains(backups, backup) {
				backups = append(backups, backup)
			}
		}
		fields["backup_urls"] = backups
	}
	if err := c.patchStationRecord(id, fields); err != nil {
		return err
	}
	c.stations[index].StreamURL = parsed.String()
	if promote {
		c.stations[index].BackupURLs = backups
	}
	return nil
}

// EditStation preserves the station ID and only patches fields changed in review.
type StationEdit struct{ Before, After Station }

func (c *Catalog) EditStation(before, after Station) error {
	return c.EditStations([]StationEdit{{Before: before, After: after}})
}

// EditStations validates every proposed edit before replacing the catalog.
func (c *Catalog) EditStations(edits []StationEdit) error {
	draft := *c
	draft.stations = slices.Clone(c.stations)
	for _, edit := range edits {
		if err := draft.draftStationEdit(edit.Before, edit.After); err != nil {
			return err
		}
	}
	if reflect.DeepEqual(c.overrides, draft.overrides) {
		return nil
	}
	if err := c.saveRecords(draft.overrides); err != nil {
		return err
	}
	c.stations = draft.stations
	return nil
}

func (c *Catalog) draftStationEdit(before, after Station) error {
	index := slices.IndexFunc(c.stations, func(station Station) bool { return station.ID == before.ID })
	if index < 0 || before.ID != after.ID || !reflect.DeepEqual(c.stations[index], before) {
		return errors.New("station changed during review; reopen the editor")
	}
	if err := ValidateStation(after); err != nil {
		return err
	}
	fields := map[string]any{}
	for _, field := range []struct {
		key       string
		old, next any
	}{
		{"name", before.Name, after.Name}, {"homepage", before.Homepage, after.Homepage},
		{"tags", before.Tags, after.Tags},
		{"genre", before.Genre, after.Genre}, {"language", before.Language, after.Language}, {"region", before.Region, after.Region}, {"moods", before.Moods, after.Moods},
		{"contexts", before.Contexts, after.Contexts}, {"energy", before.Energy, after.Energy},
		{"classification_evidence", before.ClassificationEvidence, after.ClassificationEvidence}, {"stream_url", before.StreamURL, after.StreamURL},
		{"backup_urls", before.BackupURLs, after.BackupURLs},
		{"endpoint_metadata", before.EndpointMetadata, after.EndpointMetadata},
	} {
		if !reflect.DeepEqual(field.old, field.next) {
			fields[field.key] = field.next
		}
	}
	if len(fields) == 0 {
		return nil
	}
	// Decode the reviewed fields over the existing station so this method
	// cannot silently save unrelated edits.
	patch, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	updated := before
	updated.Tags = slices.Clone(before.Tags)
	updated.BackupURLs = slices.Clone(before.BackupURLs)
	if _, changed := fields["classification_evidence"]; changed {
		updated.ClassificationEvidence = nil
	}
	updated.Moods, updated.Contexts = slices.Clone(before.Moods), slices.Clone(before.Contexts)
	if _, changed := fields["endpoint_metadata"]; changed {
		updated.EndpointMetadata = nil
	}
	if err := json.Unmarshal(patch, &updated); err != nil {
		return err
	}
	if err := c.buildStationPatch(before.ID, fields); err != nil {
		return err
	}
	c.stations[index] = updated
	return nil
}

func (c *Catalog) patchStationRecord(id string, updates map[string]any) error {
	draft := *c
	if err := draft.buildStationPatch(id, updates); err != nil {
		return err
	}
	return c.saveRecords(draft.overrides)
}

func (c *Catalog) buildStationPatch(id string, updates map[string]any) error {
	records := slices.Clone(c.overrides)
	fields := make(map[string]json.RawMessage)
	recordIndex := len(records)
	for i, raw := range records {
		var record map[string]json.RawMessage
		if err := json.Unmarshal(raw, &record); err != nil {
			return err
		}
		var existingID string
		if err := json.Unmarshal(record["id"], &existingID); err == nil && existingID == id {
			recordIndex, fields = i, record
			break
		}
	}
	fields["id"], _ = json.Marshal(id)
	for key, value := range updates {
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		fields[key] = encoded
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	if recordIndex == len(records) {
		records = append(records, data)
	} else {
		records[recordIndex] = data
	}
	c.overrides = records
	return nil
}

// RefreshFeed replaces only catalog stations associated with the reviewed feed.
func (c *Catalog) RefreshFeed(origin string, upserts []Station, removals []string) error {
	changes := make(map[string]Station, len(upserts))
	removed := make(map[string]bool, len(removals))
	for _, id := range removals {
		removed[id] = true
	}
	for _, station := range upserts {
		if err := ValidateStation(station); err != nil {
			return err
		}
		changes[station.ID] = station
	}
	for _, station := range c.stations {
		_, update := changes[station.ID]
		if (update || removed[station.ID]) && station.ImportedFrom != origin {
			return fmt.Errorf("station %q does not belong to this feed", station.ID)
		}
	}

	var records []json.RawMessage
	for _, raw := range c.overrides {
		var record struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &record); err != nil {
			return err
		}
		if _, replacing := changes[record.ID]; !replacing && !removed[record.ID] {
			records = append(records, raw)
		}
	}
	for _, station := range upserts {
		data, err := json.Marshal(station)
		if err != nil {
			return err
		}
		records = append(records, data)
	}
	if err := c.saveRecordsFrom(records, "Feed refresh"); err != nil {
		return err
	}
	c.stations = slices.DeleteFunc(c.stations, func(station Station) bool {
		_, replacing := changes[station.ID]
		return replacing || removed[station.ID]
	})
	c.stations = append(c.stations, upserts...)
	return nil
}

func (c *Catalog) saveRecords(records []json.RawMessage) error {
	return c.saveRecordsFrom(records, "Reviewed catalog edit")
}

func (c *Catalog) saveRecordsFrom(records []json.RawMessage, source string) error {
	unlock, err := lockCatalog(c.path)
	if err != nil {
		return err
	}
	defer unlock()
	current, err := os.ReadFile(c.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !bytes.Equal(current, c.original) {
		return errors.New("station catalog changed during review; reopen the import")
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if !bytes.Equal(current, data) {
		undo, err := json.Marshal(catalogUndo{Before: current, After: data})
		if err != nil {
			return err
		}
		if err := writeCatalogFile(c.path+".undo", undo); err != nil {
			return err
		}
		if err := writeCatalogFile(c.path, data); err != nil {
			return err
		}
		_ = recordCatalogChange(c.path, source, current, data)
	}
	c.original, c.overrides = data, records
	return nil
}

func writeCatalogFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".stations-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
