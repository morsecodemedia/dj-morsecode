package radio

import (
	"path/filepath"
	"testing"
)

func TestCatalogReconciliationUndoRejectsChangedReview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stations.json")
	c, err := LoadCatalog(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	left := Station{ID: "left-fixture", Name: "Left", StreamURL: "https://example.test/left"}
	right := Station{ID: "right-fixture", Name: "Right", StreamURL: "https://example.test/right"}
	if err := c.Add([]Station{left, right}); err != nil {
		t.Fatal(err)
	}
	if err := c.ReconcileStations(left.ID, []string{left.ID, right.ID}); err != nil {
		t.Fatal(err)
	}
	stations := c.Stations()
	if len(stations) != 1 || len(stations[0].Aliases) != 1 || stations[0].Aliases[0] != right.ID ||
		len(stations[0].BackupURLs) != 1 || stations[0].BackupURLs[0] != right.StreamURL {
		t.Fatalf("reconciliation lost a station ID or endpoint: %+v", stations)
	}
	undo, err := c.ReviewRollback()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ReplaceStationStream(left.ID, "https://example.test/changed"); err != nil {
		t.Fatal(err)
	}
	if err := undo.Apply(); err == nil {
		t.Fatal("stale undo succeeded")
	}
	undo, err = c.ReviewRollback()
	if err != nil {
		t.Fatal(err)
	}
	if err := undo.Apply(); err != nil {
		t.Fatal(err)
	}
	reopened, err := LoadCatalog(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	stations = reopened.Stations()
	if len(stations) != 1 || stations[0].StreamURL != left.StreamURL || len(stations[0].Aliases) != 1 {
		t.Fatalf("rollback did not restore reconciliation state: %+v", stations)
	}
}

func TestCatalogHistoryRestoresOneFieldAndRejectsConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stations.json")
	c, err := LoadCatalog(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	item := Station{ID: "history-fixture", Name: "Before", StreamURL: "https://example.test/original"}
	if err := c.Add([]Station{item}); err != nil {
		t.Fatal(err)
	}
	item.Name, item.StreamURL = "After", "https://example.test/updated"
	if err := c.MergeStations([]Station{item}); err != nil {
		t.Fatal(err)
	}
	history, err := c.History()
	if err != nil || len(history) != 2 {
		t.Fatalf("catalog history: %v, %v", history, err)
	}
	for _, field := range history[0].Fields {
		if field.Field != "name" {
			continue
		}
		if err := c.RollbackFields([]CatalogFieldChange{field}); err != nil {
			t.Fatal(err)
		}
		reopened, err := LoadCatalog(path, nil)
		if err != nil {
			t.Fatal(err)
		}
		items := reopened.Stations()
		if len(items) != 1 || items[0].Name != "Before" || items[0].StreamURL != item.StreamURL {
			t.Fatalf("rollback affected unrelated fields: %+v", items)
		}
		if err := reopened.RollbackFields([]CatalogFieldChange{field}); err == nil {
			t.Fatal("rollback accepted an already changed field")
		}
		return
	}
	t.Fatal("history omitted the name field")
}
