package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

// printStationProvenanceAudit reports catalog history for one station without
// exposing query parameters or fragments from any URL-valued field.
func printStationProvenanceAudit(catalog *radio.Catalog, stationID string, out io.Writer) error {
	if catalog == nil {
		return fmt.Errorf("catalog is unavailable")
	}
	history, err := catalog.History()
	if err != nil {
		return err
	}
	var found bool
	for _, entry := range history {
		fields := slices.DeleteFunc(slices.Clone(entry.Fields), func(change radio.CatalogFieldChange) bool { return change.StationID != stationID })
		if len(fields) == 0 {
			continue
		}
		found = true
		fmt.Fprintf(out, "%s · source %s\n", entry.At.Format("2006-01-02 15:04:05Z07:00"), auditSafeText(entry.Source))
		for _, field := range fields {
			before := auditFieldValue(field.Before)
			after := auditFieldValue(field.After)
			fmt.Fprintf(out, "  %s: %s → %s\n", auditSafeText(field.Field), before, after)
		}
	}
	if !found {
		fmt.Fprintf(out, "No catalog history for station %s.\n", auditSafeText(stationID))
	}
	return nil
}

func auditFieldValue(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return "∅"
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		value = string(raw)
	}
	return auditSafeText(value)
}

var auditURLPattern = regexp.MustCompile(`(?i)https?://[^\s"<>]+`)

func auditSafeText(value string) string {
	value = auditURLPattern.ReplaceAllStringFunc(value, func(address string) string {
		parsed, err := url.Parse(address)
		if err != nil {
			return "[invalid URL]"
		}
		parsed.User = nil
		parsed.RawQuery, parsed.Fragment, parsed.RawFragment = "", "", ""
		parsed.ForceQuery = false
		return parsed.String()
	})
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(value)
}
