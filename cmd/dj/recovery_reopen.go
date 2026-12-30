package main

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func recoveryReader[T any](path string) error {
	_, err := readOptionalJSON[T](path)
	return err
}

func reopenRecoveryFiles(root string, files map[string][]byte, out io.Writer) error {
	path := func(name string) string { return filepath.Join(root, name) }
	catalog, err := radio.LoadBuiltinCatalog(path("stations.json"))
	if err != nil {
		return fmt.Errorf("reopen stations.json: %w", err)
	}
	if _, ok := files["media-queue.json"]; ok {
		queue, err := readQueueState(path("media-queue.json"))
		if err != nil {
			return err
		}
		raw := bytes.TrimSpace(files["media-queue.json"])
		if len(raw) > 0 && raw[0] == '[' {
			fmt.Fprintf(out, "Queue legacy format loaded · %d upcoming items\n", len(queue.Upcoming))
		}
		for _, entry := range queue.Skipped {
			if !entry.Item.Valid() {
				return fmt.Errorf("reopened queue contains an invalid skipped reference")
			}
		}
	}
	if _, ok := files["media-progress.json"]; ok {
		positions, err := readMediaProgress(path("media-progress.json"))
		if err != nil {
			return err
		}
		for _, position := range positions {
			if position < 0 {
				return fmt.Errorf("reopened media progress contains a negative position")
			}
		}
	}
	if _, ok := files["audiobook-parts.json"]; ok {
		if _, err := readAudiobookPartProgress(path("audiobook-parts.json")); err != nil {
			return err
		}
	}
	if _, ok := files["followed-radio-shows.json"]; ok {
		shows, err := readOptionalJSON[[]followedRadioShow](path("followed-radio-shows.json"))
		if err != nil {
			return err
		}
		stations := catalog.Stations()
		for _, show := range shows {
			if !slices.ContainsFunc(stations, func(s radio.Station) bool {
				return s.ID == show.StationID || slices.Contains(s.Aliases, show.StationID)
			}) {
				fmt.Fprintf(out, "Followed show %q references unavailable station %q\n", show.Title, show.StationID)
			}
		}
	}
	readers := []struct {
		name string
		read func(string) error
	}{
		{"setup.json", recoveryReader[setupSettings]},
		{"shortcuts.json", recoveryReader[[]shortcutBinding]},
		{"home-layout.json", recoveryReader[homeLayout]},
		{"station-variety.json", recoveryReader[stationVariety]},
		{"audio-leveling.json", recoveryReader[audioLeveling]},
		{"spoken-speed.json", recoveryReader[float64]},
		{"listening-profiles.json", recoveryReader[[]listeningProfile]},
		{"history-retention.json", recoveryReader[observation.HistoryRetention]},
		{"podcasts.json", recoveryReader[[]podcastSubscription]},
		{"smart-queues.json", recoveryReader[[]smartQueueRule]},
		{"local-relinks.json", recoveryReader[map[string]source.MediaItem]},
		{"external-catalogs.json", recoveryReader[[]string]},
		{"dj-schedule.json", recoveryReader[[]djScheduleRule]},
		{"show-reminders.json", recoveryReader[reminderSettings]},
		{"podcast-cleanup.json", recoveryReader[map[string]podcastCleanupRule]},
		{"spoken-preferences.json", recoveryReader[spokenPreferenceFile]},
		{"remote-libraries.json", recoveryReader[[]remoteLibraryConfig]},
		{radioLyricOffsetsFile, recoveryReader[map[string]int64]},
		{radioEndpointOffsetsFile, recoveryReader[map[string]int64]},
		{recordingLyricOffsetsFile, recoveryReader[map[string]int64]},
		{recordingLyricChoicesFile, recoveryReader[map[string]int]},
		{radioPublisherSourcesFile, recoveryReader[map[string]string]},
		{"station-endpoint-recovery.json", recoveryReader[map[string]endpointRecoveryPreference]},
		{"station-rotation-constraints.json", recoveryReader[stationRotationConstraints]},
		{"schedule-exceptions.json", recoveryReader[scheduleExceptions]},
		{radioCalibrationHistoryFile, recoveryReader[map[string][]endpointCalibrationEdit]},
		{lyricCoverageRetentionFile, recoveryReader[int]},
		{reviewedEditionFile, recoveryReader[reviewedDJEdition]},
		{podcastEpisodeAliasesFile, recoveryReader[map[string]map[string]string]},
	}
	for _, reader := range readers {
		if _, ok := files[reader.name]; !ok {
			continue
		}
		if err := reader.read(path(reader.name)); err != nil {
			return fmt.Errorf("reopen %s: %w", reader.name, err)
		}
	}
	return nil
}
