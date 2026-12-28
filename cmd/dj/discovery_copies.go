package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func recordingGroup(item source.MediaItem) [3]string {
	if item.Kind != source.MediaTrack {
		return [3]string{}
	}
	switch item.Ref.Source.Kind {
	case source.KindLocal, source.KindJellyfin, source.KindNavidrome:
	default:
		return [3]string{}
	}
	normalize := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	key := [3]string{normalize(item.Artist), normalize(item.Title), normalize(item.Album)}
	if id := strings.ToLower(item.RecordingID); recordingIDPattern.MatchString(id) {
		key[2] = "mb:" + id
	} else if id := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(item.ISRC), "-", "")); len(id) == 12 && !strings.ContainsAny(id, " /") {
		key[2] = "isrc:" + id
	}
	if slices.Contains(key[:], "") {
		return [3]string{}
	}
	return key
}

func discoveryRowsWithCopies(rows []discoveryRow) ([]discoveryRow, int) {
	return discoveryRowsWithReviewedCopies(rows, nil)
}

type recordingCopyPair struct{ Left, Right string }

func copySourceKey(item source.MediaItem) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(progressKey(item))))
}

func discoveryRowsWithReviewedCopies(rows []discoveryRow, denied map[recordingCopyPair]bool) ([]discoveryRow, int) {
	preferences := strings.FieldsFunc(os.Getenv("DJ_MORSECODE_RECORDING_COPY_ORDER"), func(r rune) bool { return r == ',' })
	for i := range preferences {
		preferences[i] = strings.ToLower(strings.TrimSpace(preferences[i]))
	}
	rank := func(item source.MediaItem) int {
		kind := string(item.Ref.Source.Kind)
		for i, preferred := range preferences {
			if preferred == kind || item.Ref.Source.ID != "" && preferred == kind+":"+strings.ToLower(item.Ref.Source.ID) {
				return i
			}
		}
		return len(preferences)
	}
	var raw []discoveryRow
	for _, row := range rows {
		copies := row.Copies
		row.Copies = nil
		raw = append(raw, row)
		raw = append(raw, copies...)
	}
	groups := make(map[[3]string][]int)
	for i, row := range raw {
		key := recordingGroup(row.Media)
		if key != ([3]string{}) && row.History == nil && row.Bookmark == nil && row.Note == nil {
			groups[key] = append(groups[key], i)
		}
	}
	hidden := make(map[int]bool)
	for _, indexes := range groups {
		if len(indexes) < 2 {
			continue
		}
		var disc, track int
		var shortest, longest time.Duration
		album := strings.ToLower(raw[indexes[0]].Media.Album)
		var ids, isrcs string
		providers := make(map[source.Kind]bool)
		valid := true
		for _, index := range indexes {
			item := raw[index].Media
			kind := item.Ref.Source.Kind
			if item.Duration > 0 {
				if shortest == 0 || item.Duration < shortest {
					shortest = item.Duration
				}
				longest = max(longest, item.Duration)
			}
			sameAlbum := strings.EqualFold(item.Album, album)
			if providers[kind] || longest-shortest > 2*time.Second ||
				sameAlbum && (disc > 0 && item.DiscNumber > 0 && item.DiscNumber != disc || track > 0 && item.TrackNumber > 0 && item.TrackNumber != track) ||
				ids != "" && item.RecordingID != "" && !strings.EqualFold(ids, item.RecordingID) ||
				isrcs != "" && item.ISRC != "" && !strings.EqualFold(isrcs, item.ISRC) {
				valid = false
				break
			}
			providers[kind] = true
			if sameAlbum {
				disc, track = max(disc, item.DiscNumber), max(track, item.TrackNumber)
			}
			if item.RecordingID != "" {
				ids = item.RecordingID
			}
			if item.ISRC != "" {
				isrcs = item.ISRC
			}
		}
		if !valid {
			continue
		}
		// A reviewed false-positive source pair keeps every copy independently visible.
		for i := 0; i < len(indexes); i++ {
			for j := i + 1; j < len(indexes); j++ {
				left, right := copySourceKey(raw[indexes[i]].Media), copySourceKey(raw[indexes[j]].Media)
				if left > right {
					left, right = right, left
				}
				if denied[recordingCopyPair{left, right}] {
					valid = false
					break
				}
			}
			if !valid {
				break
			}
		}
		if !valid {
			continue
		}
		if len(preferences) > 0 {
			// Keep the group in its original result position while promoting the preferred copy.
			order := slices.Clone(indexes)
			slices.SortStableFunc(order, func(a, b int) int { return rank(raw[a].Media) - rank(raw[b].Media) })
			preferred := make([]discoveryRow, len(order))
			for i, index := range order {
				preferred[i] = raw[index]
			}
			for i, index := range indexes {
				raw[index] = preferred[i]
			}
		}
		for _, index := range indexes[1:] {
			raw[indexes[0]].Copies = append(raw[indexes[0]].Copies, raw[index])
			hidden[index] = true
		}
	}
	var next []discoveryRow
	for i, row := range raw {
		if !hidden[i] {
			next = append(next, row)
		}
	}
	return next, len(hidden)
}

func (m model) updateDiscoveryCopies(key string) model {
	v := &m.Discovery
	row := v.Rows[v.Index]
	switch key {
	case "esc":
		v.CopiesOpen = false
	case "up", "k":
		v.CopyIndex = max(0, v.CopyIndex-1)
	case "down", "j":
		v.CopyIndex = min(len(row.Copies), v.CopyIndex+1)
	case "d":
		if v.CopyIndex == 0 {
			v.Status = "Select another copy to review it against the primary copy."
			return m
		}
		if err := reviewFalseRecordingCopy(row.Media, row.Copies[v.CopyIndex-1].Media); err != nil {
			v.Status = err.Error()
			return m
		}
		denied, err := reviewedRecordingCopyPairs()
		if err != nil {
			v.Status = err.Error()
			return m
		}
		v.Rows, _ = discoveryRowsWithReviewedCopies(v.Rows, denied)
		v.Index = min(v.Index, len(v.Rows)-1)
		v.CopiesOpen = false
		v.Status = "Reviewed copies now appear separately."
	case "enter", "a", "N":
		item := row.Media
		if v.CopyIndex > 0 {
			item = row.Copies[v.CopyIndex-1].Media
		}
		if key == "a" || key == "N" {
			m = m.queueMediaGroup([]source.MediaItem{item}, key == "N")
			m.Discovery.Status = m.PlaybackStatus
		} else {
			next, started := m.loadSourceMedia(item)
			if started {
				if next.Discovery.Cancel != nil {
					next.Discovery.Cancel()
				}
				next.Discovery.Open, next.Discovery.CopiesOpen = false, false
			} else {
				next.Discovery.Status = next.PlaybackStatus
			}
			return next
		}
	}
	return m
}

func (m model) renderDiscoveryCopies() string {
	v := m.Discovery
	row := v.Rows[v.Index]
	rows := []string{row.Label}
	for i, copy := range append([]discoveryRow{row}, row.Copies...) {
		line := fmt.Sprintf("%s · %s", copy.Group, copy.Media.Album)
		if i == v.CopyIndex {
			line = "▶ " + line
		}
		rows = append(rows, line)
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("RECORDING COPIES", rows, m.Width, "enter play • a queue • N play next • d separate • ↑/↓ select • esc back")
}
