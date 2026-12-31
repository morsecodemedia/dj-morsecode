package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func classifyStation(executable string, proposal *radio.StationProposal, review map[string][]radio.FieldEvidence, evidence []stationEvidence, taxonomy map[string][]string) (name *radio.FieldEvidence, err error) {
	type fact struct{ Source, Text string }
	clean := make([]fact, 0, len(evidence))
	for _, item := range evidence {
		if strings.TrimSpace(item.text) != "" {
			clean = append(clean, fact{item.source, item.text})
		}
	}
	for field, values := range taxonomy {
		taxonomy[field] = slices.Compact(slices.Sorted(slices.Values(values)))
	}
	request, err := json.Marshal(struct {
		Evidence    []fact
		Taxonomy    map[string][]string
		EnergyRange [2]int
	}{clean, taxonomy, [2]int{1, 5}})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable)
	cmd.Env = []string{}
	for _, name := range []string{"PATH", "LANG", "LC_ALL", "TMPDIR", "TMP", "TEMP", "SYSTEMROOT"} {
		if value, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
	}
	cmd.Stdin = bytes.NewReader(request)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(pipe, 64<<10))
	if len(data) == 64<<10 {
		_ = cmd.Process.Kill()
	}
	if waitErr := cmd.Wait(); waitErr != nil {
		return nil, fmt.Errorf("classifier command failed")
	}
	if err != nil {
		return nil, err
	}
	var suggestions map[string][]struct {
		Value    string
		Evidence int
	}
	if err := json.Unmarshal(data, &suggestions); err != nil {
		return nil, fmt.Errorf("invalid classifier response")
	}
	for _, suggestion := range suggestions["name"] {
		value := cleanStationName(suggestion.Value)
		if value == "" || strings.EqualFold(value, proposal.Name) || len([]rune(value)) > 100 ||
			suggestion.Evidence < 0 || suggestion.Evidence >= len(clean) {
			continue
		}
		fact := clean[suggestion.Evidence]
		name = &radio.FieldEvidence{Value: value, Source: "Classifier via " + fact.Source, Text: fact.Text}
		break
	}
	for _, field := range []string{"genre", "tags", "moods", "contexts", "energy", "language", "region"} {
		var values []string
		for _, suggestion := range suggestions[field] {
			value := strings.TrimSpace(suggestion.Value)
			if suggestion.Evidence < 0 || suggestion.Evidence >= len(clean) {
				continue
			}
			if field == "energy" {
				level, err := strconv.Atoi(value)
				if err != nil || level < 1 || level > 5 {
					continue
				}
				proposal.Energy = level
				value = strconv.Itoa(level)
			} else {
				index := slices.IndexFunc(taxonomy[field], func(term string) bool { return strings.EqualFold(term, value) })
				if index < 0 || value == "" {
					continue
				}
				value = taxonomy[field][index]
			}
			if slices.Contains(values, value) {
				continue
			}
			values = append(values, value)
			fact := clean[suggestion.Evidence]
			if field == "language" && (fact.Source != "Publisher HTML language" || radio.StationLanguage(fact.Text) != value) || field == "region" && (!strings.HasSuffix(fact.Source, " country code") || radio.StationRegion(fact.Text) != value) {
				values = values[:len(values)-1]
				continue
			}
			review[field] = append(review[field], radio.FieldEvidence{Value: value, Source: "Classifier via " + fact.Source, Text: fact.Text})
			if field == "energy" || field == "genre" || field == "language" || field == "region" {
				break
			}
		}
		if len(values) == 0 {
			continue
		}
		switch field {
		case "genre":
			proposal.Genre = values[0]
		case "language":
			proposal.Language = values[0]
		case "region":
			proposal.Region = values[0]
		case "tags":
			proposal.Tags = values
		case "moods":
			proposal.Moods = values
		case "contexts":
			proposal.Contexts = values
		}
	}
	return name, nil
}
