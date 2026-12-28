package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func TestPrintStationProvenanceAuditRedactsURLQuery(t *testing.T) {
	setStationImportConfig(t)
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.Add([]radio.Station{{ID: "provenance-audit-fixture", Name: "Fixture", StreamURL: "https://radio.example/live", Homepage: "https://radio.example/old?token=secret"}}); err != nil {
		t.Fatal(err)
	}
	stations := catalog.Stations()
	station := &stations[len(stations)-1]
	after := *station
	after.Homepage = "https://radio.example/new?api_key=hidden"
	if err := catalog.EditStation(*station, after); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := printStationProvenanceAudit(catalog, "provenance-audit-fixture", &output); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, want := range []string{"edit", "homepage", "https://radio.example/old", "https://radio.example/new"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q: %s", want, text)
		}
	}
	for _, secret := range []string{"secret", "hidden", "token=", "api_key="} {
		if strings.Contains(text, secret) {
			t.Errorf("output leaked %q: %s", secret, text)
		}
	}
}
