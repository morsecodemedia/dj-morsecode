package main

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

const backupEvidenceFile = "radio-backup-evidence.json"

type backupObservation struct {
	Artist, Title, Program string
	Boundary               time.Time
}

type backupEvidencePair struct {
	Primary, Backup backupObservation
}

type backupMetadataEvidence struct {
	ReviewedAt                                    time.Time
	PrimaryKey                                    string
	Samples, IdentityMismatches, TimingMismatches int
}

func (e backupMetadataEvidence) blocksTiming(now time.Time) bool {
	return e.Samples > 0 && !e.ReviewedAt.After(now) && now.Sub(e.ReviewedAt) < 30*24*time.Hour &&
		(e.IdentityMismatches > 0 || e.TimingMismatches > 0)
}

func compareBackupEvidence(pairs []backupEvidencePair, now time.Time) (backupMetadataEvidence, error) {
	e := backupMetadataEvidence{ReviewedAt: now.UTC(), Samples: len(pairs)}
	if len(pairs) == 0 || len(pairs) > 20 {
		return e, fmt.Errorf("provide 1–20 paired observations")
	}
	same := func(a, b string) bool {
		return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
	}
	for _, pair := range pairs {
		a, b := pair.Primary, pair.Backup
		if a.Boundary.IsZero() || b.Boundary.IsZero() || a.Boundary.After(now) || b.Boundary.After(now) ||
			now.Sub(a.Boundary) > 7*24*time.Hour || now.Sub(b.Boundary) > 7*24*time.Hour ||
			strings.TrimSpace(a.Title) == "" || strings.TrimSpace(b.Title) == "" ||
			strings.TrimSpace(a.Artist) == "" || strings.TrimSpace(b.Artist) == "" {
			return e, fmt.Errorf("each observation needs an artist, title, and boundary from the last seven days")
		}
		if !same(a.Title, b.Title) || !same(a.Artist, b.Artist) || a.Program != "" && b.Program != "" && !same(a.Program, b.Program) {
			e.IdentityMismatches++
		}
		if a.Boundary.Sub(b.Boundary).Abs() > 2*time.Second {
			e.TimingMismatches++
		}
	}
	return e, nil
}

func reviewBackupEvidence(args []string, in io.Reader, out io.Writer, now time.Time) error {
	if len(args) != 4 || args[1] != "--review" {
		return fmt.Errorf("use dj station-backup-metadata STATION_ID --review ENDPOINT FILE.json")
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	i := slices.IndexFunc(stations, func(s radio.Station) bool { return s.ID == args[0] })
	if i < 0 {
		return fmt.Errorf("unknown station ID")
	}
	station := stations[i]
	endpoints := station.Endpoints(radio.StreamPreference{})
	index, err := strconv.Atoi(args[2])
	if err != nil || index < 2 || index > len(endpoints) {
		return fmt.Errorf("choose a backup endpoint number from station-backup-metadata")
	}
	address := endpoints[index-1]
	pairs, err := readOfflineAuditFile[[]backupEvidencePair](args[3], 64<<10)
	if err != nil {
		return err
	}
	evidence, err := compareBackupEvidence(pairs, now)
	if err != nil {
		return err
	}
	evidence.PrimaryKey = radioEndpointKey(station.ID, station.StreamURL)
	fmt.Fprintf(out, "Endpoint %d · %d comparisons · %d identity mismatches · %d timing mismatches\n", index, evidence.Samples, evidence.IdentityMismatches, evidence.TimingMismatches)
	if evidence.blocksTiming(now) {
		fmt.Fprintln(out, "Use plain lyrics on this endpoint for 30 days or until newer evidence is approved.")
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	path, err := appConfigPath(backupEvidenceFile)
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		latest, err := radio.OpenUserCatalog()
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(latest.Stations(), func(s radio.Station) bool {
			return s.ID == station.ID && s.StreamURL == station.StreamURL && slices.Equal(s.Endpoints(radio.StreamPreference{}), endpoints)
		}) {
			return errStateChanged
		}
		entries, err := readOptionalJSON[map[string]backupMetadataEvidence](path)
		if err != nil {
			return err
		}
		if entries == nil {
			entries = make(map[string]backupMetadataEvidence)
		}
		for key, value := range entries {
			if now.Sub(value.ReviewedAt) >= 30*24*time.Hour {
				delete(entries, key)
			}
		}
		key := radioEndpointKey(station.ID, address)
		if entries[key].ReviewedAt.After(evidence.ReviewedAt) {
			return errStateChanged
		}
		entries[key] = evidence
		return saveStateJSON(path, entries)
	})
}

func endpointBackupEvidence(station radio.Station, address string) backupMetadataEvidence {
	if address == station.StreamURL || address == "" {
		return backupMetadataEvidence{}
	}
	path, err := appConfigPath(backupEvidenceFile)
	if err != nil {
		return backupMetadataEvidence{}
	}
	entries, err := readOptionalJSON[map[string]backupMetadataEvidence](path)
	e := entries[radioEndpointKey(station.ID, address)]
	if err != nil || e.PrimaryKey != radioEndpointKey(station.ID, station.StreamURL) {
		return backupMetadataEvidence{}
	}
	return e
}
