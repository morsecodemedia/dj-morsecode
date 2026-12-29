package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type catalogEvidencePlan struct {
	Version  int
	Baseline string
	Edits    []radio.StationEdit
}

func catalogEvidenceBaseline(stations []radio.Station) string {
	data, _ := json.Marshal(stations)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func writeCatalogEvidencePlan(path string, stations []radio.Station, edits []radio.StationEdit) error {
	file, err := stateFile(path)
	if err != nil {
		return err
	}
	writer := json.NewEncoder(file)
	writer.SetIndent("", "  ")
	return finishStateExport(file, writer.Encode(catalogEvidencePlan{Version: 1, Baseline: catalogEvidenceBaseline(stations), Edits: edits}))
}

func applyCatalogEvidencePlan(path string, in io.Reader, out io.Writer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (4<<20)+1))
	if err != nil {
		return err
	}
	var plan catalogEvidencePlan
	if len(data) > 4<<20 || json.Unmarshal(data, &plan) != nil || plan.Version != 1 || len(plan.Edits) == 0 || len(plan.Edits) > 20 {
		return fmt.Errorf("invalid catalog evidence plan")
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	if plan.Baseline != catalogEvidenceBaseline(catalog.Stations()) {
		return errStateChanged
	}
	for _, edit := range plan.Edits {
		before, after := edit.Before, edit.After
		allowed := before
		allowed.Genre, allowed.Tags, allowed.Moods, allowed.Contexts = after.Genre, after.Tags, after.Moods, after.Contexts
		allowed.ClassificationEvidence = after.ClassificationEvidence
		if !reflect.DeepEqual(allowed, after) {
			return fmt.Errorf("plan contains non-evidence changes")
		}
		fmt.Fprintf(out, "%s · genre %q → %q · tags %q → %q · moods %q → %q · contexts %q → %q\n", ui.PlainLine(before.ID), before.Genre, after.Genre, before.Tags, after.Tags, before.Moods, after.Moods, before.Contexts, after.Contexts)
		for field, facts := range after.ClassificationEvidence {
			if reflect.DeepEqual(before.ClassificationEvidence[field], facts) {
				continue
			}
			for _, fact := range facts {
				fmt.Fprintf(out, "  %s · %q · %q\n", field, fact.Value, fact.Source)
			}
		}
	}
	yes, err := confirmTransfer(in, out)
	if err != nil || !yes {
		return err
	}
	if err := saveRecovery("before catalog evidence plan"); err != nil {
		return err
	}
	return catalog.EditStations(plan.Edits)
}
