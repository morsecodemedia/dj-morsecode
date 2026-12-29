package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"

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

func readCatalogEvidencePlan(path string) (catalogEvidencePlan, error) {
	file, err := os.Open(path)
	if err != nil {
		return catalogEvidencePlan{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (4<<20)+1))
	if err != nil {
		return catalogEvidencePlan{}, err
	}
	var plan catalogEvidencePlan
	if len(data) > 4<<20 || json.Unmarshal(data, &plan) != nil || plan.Version != 1 || len(plan.Edits) == 0 || len(plan.Edits) > 20 {
		return catalogEvidencePlan{}, fmt.Errorf("invalid catalog evidence plan")
	}
	return plan, nil
}

func applyCatalogEvidencePlan(path string, in io.Reader, out io.Writer) error {
	plan, err := readCatalogEvidencePlan(path)
	if err != nil {
		return err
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

func rereviewCatalogEvidencePlan(input, output string, out io.Writer) error {
	plan, err := readCatalogEvidencePlan(input)
	if err != nil {
		return err
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	var revised []radio.StationEdit
	for _, edit := range plan.Edits {
		i := slices.IndexFunc(stations, func(station radio.Station) bool { return station.ID == edit.Before.ID })
		if i < 0 {
			fmt.Fprintf(out, "%s · station removed\n", ui.PlainLine(edit.Before.ID))
			continue
		}
		current := stations[i]
		next := current
		next.ClassificationEvidence = maps.Clone(current.ClassificationEvidence)
		if next.ClassificationEvidence == nil {
			next.ClassificationEvidence = make(map[string][]radio.FieldEvidence)
		}
		status := func(field string, before, after, value any) bool {
			if reflect.DeepEqual(before, after) {
				return false
			}
			if reflect.DeepEqual(value, before) {
				fmt.Fprintf(out, "%s · %s · carried forward\n", current.ID, field)
				return true
			}
			fmt.Fprintf(out, "%s · %s · changed since original review\n", current.ID, field)
			return false
		}
		fields := []struct {
			name                   string
			before, after, current any
			apply                  func()
		}{
			{"genre", edit.Before.Genre, edit.After.Genre, current.Genre, func() { next.Genre = edit.After.Genre }},
			{"tags", edit.Before.Tags, edit.After.Tags, current.Tags, func() { next.Tags = edit.After.Tags }},
			{"moods", edit.Before.Moods, edit.After.Moods, current.Moods, func() { next.Moods = edit.After.Moods }},
			{"contexts", edit.Before.Contexts, edit.After.Contexts, current.Contexts, func() { next.Contexts = edit.After.Contexts }},
		}
		for _, field := range fields {
			valueChanged := !reflect.DeepEqual(field.before, field.after)
			evidenceChanged := !reflect.DeepEqual(edit.Before.ClassificationEvidence[field.name], edit.After.ClassificationEvidence[field.name])
			if !valueChanged && !evidenceChanged {
				continue
			}
			before := []any{field.before, edit.Before.ClassificationEvidence[field.name]}
			after := []any{field.after, edit.After.ClassificationEvidence[field.name]}
			currentValue := []any{field.current, current.ClassificationEvidence[field.name]}
			if !status(field.name, before, after, currentValue) {
				continue
			}
			field.apply()
			if evidence := edit.After.ClassificationEvidence[field.name]; len(evidence) > 0 {
				next.ClassificationEvidence[field.name] = evidence
			} else {
				delete(next.ClassificationEvidence, field.name)
			}
		}
		if len(next.ClassificationEvidence) == 0 && current.ClassificationEvidence == nil {
			next.ClassificationEvidence = nil
		}
		if !reflect.DeepEqual(current, next) {
			revised = append(revised, radio.StationEdit{Before: current, After: next})
		}
	}
	if len(revised) == 0 {
		_, err = fmt.Fprintln(out, "No proposals could be carried forward.")
		return err
	}
	return writeCatalogEvidencePlan(output, stations, revised)
}
