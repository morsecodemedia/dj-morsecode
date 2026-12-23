package radio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"
)

type catalogChange struct {
	At            time.Time
	Source        string
	Before, After []byte
}

type CatalogFieldChange struct {
	StationID, Field string
	Before, After    json.RawMessage
}

type CatalogHistoryEntry struct {
	At     time.Time
	Source string
	Fields []CatalogFieldChange
}

func readCatalogChanges(path string) ([]catalogChange, error) {
	data, err := os.ReadFile(path + ".history")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var changes []catalogChange
	err = json.Unmarshal(data, &changes)
	return changes, err
}

func recordCatalogChange(path, source string, before, after []byte) error {
	changes, err := readCatalogChanges(path)
	if err != nil {
		return err
	}
	changes = append([]catalogChange{{time.Now(), source, before, after}}, changes...)
	data, err := json.Marshal(changes[:min(12, len(changes))])
	if err != nil {
		return err
	}
	return writeCatalogFile(path+".history", data)
}

type rawCatalog map[string]map[string]json.RawMessage

func catalogRecords(data []byte) (rawCatalog, error) {
	records := make(rawCatalog)
	if len(data) == 0 {
		return records, nil
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		var id string
		if err := json.Unmarshal(row["id"], &id); err != nil {
			return nil, err
		}
		records[id] = row
	}
	return records, nil
}

func (c *Catalog) History() ([]CatalogHistoryEntry, error) {
	changes, err := readCatalogChanges(c.path)
	if err != nil {
		return nil, err
	}
	var result []CatalogHistoryEntry
	for _, change := range changes {
		before, e1 := catalogRecords(change.Before)
		after, e2 := catalogRecords(change.After)
		if err := errors.Join(e1, e2); err != nil {
			return nil, err
		}
		entry := CatalogHistoryEntry{At: change.At, Source: change.Source}
		ids := slices.Sorted(maps.Keys(before))
		ids = append(ids, slices.Sorted(maps.Keys(after))...)
		slices.Sort(ids)
		for _, id := range slices.Compact(ids) {
			old, next := before[id], after[id]
			if old == nil || next == nil {
				a, _ := json.Marshal(old)
				b, _ := json.Marshal(next)
				entry.Fields = append(entry.Fields, CatalogFieldChange{id, "", a, b})
				continue
			}
			keys := slices.Sorted(maps.Keys(old))
			keys = append(keys, slices.Sorted(maps.Keys(next))...)
			slices.Sort(keys)
			for _, key := range slices.Compact(keys) {
				if !bytes.Equal(old[key], next[key]) {
					entry.Fields = append(entry.Fields, CatalogFieldChange{id, key, old[key], next[key]})
				}
			}
		}
		result = append(result, entry)
	}
	return result, nil
}

func (c *Catalog) RollbackFields(changes []CatalogFieldChange) error {
	current, err := catalogRecords(c.original)
	if err != nil {
		return err
	}
	for _, change := range changes {
		row := current[change.StationID]
		if change.Field == "" {
			value, _ := json.Marshal(row)
			if !bytes.Equal(value, change.After) {
				return fmt.Errorf("station %q changed after that edit", change.StationID)
			}
			var prior map[string]json.RawMessage
			if err := json.Unmarshal(change.Before, &prior); err != nil {
				return err
			}
			if prior == nil {
				delete(current, change.StationID)
			} else {
				current[change.StationID] = prior
			}
		} else {
			if row == nil || !bytes.Equal(row[change.Field], change.After) {
				return fmt.Errorf("%s on %q changed after that edit", change.Field, change.StationID)
			}
			if len(change.Before) == 0 {
				delete(row, change.Field)
			} else {
				row[change.Field] = change.Before
			}
		}
	}
	var rows []json.RawMessage
	// Keep catalog ordering for existing stations and append restored entries.
	for _, data := range c.overrides {
		var item struct{ ID string }
		if err := json.Unmarshal(data, &item); err != nil {
			return err
		}
		if row := current[item.ID]; row != nil {
			value, err := json.Marshal(row)
			if err != nil {
				return err
			}
			rows = append(rows, value)
			delete(current, item.ID)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(current)) {
		value, err := json.Marshal(current[id])
		if err != nil {
			return err
		}
		rows = append(rows, value)
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if _, err = decodeCatalog(c.path, builtinStations, data); err != nil {
		return err
	}
	return c.saveRecordsFrom(rows, "Selective rollback")
}
