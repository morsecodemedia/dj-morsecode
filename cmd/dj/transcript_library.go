package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type transcriptSearchHit struct {
	Episode       source.MediaItem
	Text, Speaker string
	At, End       time.Duration
	Timed         bool
}

type transcriptLibrary struct {
	Open, Editing bool
	Request       uint64
	Query, Status string
	Hits          []transcriptSearchHit
	Index         int
}

type transcriptLibraryResult struct {
	Request uint64
	Hits    []transcriptSearchHit
	Err     error
}

func (m model) updateTranscriptLibrary(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.TranscriptLibrary
	if v.Editing {
		switch key.String() {
		case "esc":
			v.Editing = false
		case "enter":
			query := strings.TrimSpace(v.Query)
			if query == "" {
				return m, nil
			}
			v.Editing = false
			v.Status = "Searching downloaded transcripts…"
			v.Request++
			request := v.Request
			return m, func() tea.Msg {
				items, err := downloadedEpisodes()
				result := transcriptLibraryResult{Request: request, Err: err}
				for _, item := range items {
					transcript := readOfflineEpisodeMetadata(item).Transcript
					for i, cue := range transcript.Cues {
						if matchesTranscriptQuery(query, item, cue.Text, cue.Speaker) {
							end := transcript.CueEnd(i, 0)
							result.Hits = append(result.Hits, transcriptSearchHit{item, cue.Text, cue.Speaker, cue.Start, end, transcript.Timed && !cue.Untimed})
							if len(result.Hits) == 200 {
								return result
							}
						}
					}
				}
				return result
			}
		default:
			v.Query = editLine(v.Query, key)
		}
		return m, nil
	}
	switch key.String() {
	case "esc":
		v.Open = false
	case "/":
		v.Editing = true
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(max(0, len(v.Hits)-1), v.Index+1)
	case "b", "B":
		if len(v.Hits) > 0 {
			hit := v.Hits[v.Index]
			v.Status = "Moment saved."
			if err := saveTranscriptMoment(hit, key.String() == "B"); err != nil {
				v.Status = err.Error()
			}
		}
	case "enter":
		if len(v.Hits) > 0 {
			hit := v.Hits[v.Index]
			start := time.Duration(0)
			if hit.Timed {
				start = hit.At
			}
			m = m.playMediaBookmark(hit.Episode, start)
			m.TranscriptLibrary.Open = false
		}
	}
	return m, nil
}

func (m model) receiveTranscriptLibrary(result transcriptLibraryResult) model {
	v := &m.TranscriptLibrary
	if v.Open && v.Request == result.Request {
		v.Hits, v.Index, v.Status = result.Hits, 0, ""
		if result.Err != nil {
			v.Status = result.Err.Error()
		}
	}
	return m
}

func (m model) renderTranscriptLibrary() string {
	v := m.TranscriptLibrary
	footer := "/ search • ↑↓ result • ↵ play • b moment • B excerpt • esc"
	rows := []string{"Search  " + v.Query, "Filters: show:WORD speaker:NAME"}
	if v.Editing {
		return ui.RenderWrappedControls("OFFLINE TRANSCRIPT SEARCH", rows, m.Width, "↵ search • esc cancel")
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	} else if len(v.Hits) == 0 {
		rows = append(rows, "No transcript matches.")
	}
	count := m.visibleListRows(footer, len(rows))
	start := min(max(0, v.Index-count/2), max(0, len(v.Hits)-count))
	for i, item := range v.Hits[start:min(start+count, len(v.Hits))] {
		row := item.Episode.Title + " · " + ui.PlainLine(item.Text)
		if item.Speaker != "" {
			row = item.Speaker + " · " + row
		}
		if item.Timed {
			row = item.At.Round(time.Second).String() + " · " + row
		}
		if i+start == v.Index {
			row = "▶ " + row
		}
		rows = append(rows, row)
	}
	return ui.RenderWrappedControls("OFFLINE TRANSCRIPT SEARCH", rows, m.Width, footer)
}

func matchesTranscriptQuery(query string, item source.MediaItem, cue, speaker string) bool {
	for _, term := range strings.Fields(query) {
		field, value, _ := strings.Cut(term, ":")
		switch strings.ToLower(field) {
		case "show":
			if value == "" || !matchesDiscovery(value, item.Album, item.Artist, item.Ref.Source.URI) {
				return false
			}
		case "speaker":
			if value == "" || !matchesDiscovery(value, speaker) {
				return false
			}
		default:
			if !matchesDiscovery(term, cue) {
				return false
			}
		}
	}
	return true
}

func saveTranscriptMoment(hit transcriptSearchHit, excerpt bool) error {
	_, err := writeTranscriptMoment(hit, excerpt)
	return err
}

func writeTranscriptMoment(hit transcriptSearchHit, excerpt bool) (mediaBookmark, error) {
	if !hit.Timed {
		return mediaBookmark{}, fmt.Errorf("this cue has no playback timestamp")
	}
	var end time.Duration
	if excerpt {
		end = hit.End
		if end <= hit.At {
			return mediaBookmark{}, fmt.Errorf("this cue has no known end time")
		}
	}
	dir, err := mediaBookmarksDir(hit.Episode)
	if err != nil {
		return mediaBookmark{}, err
	}
	name := []rune(ui.PlainLine(hit.Text))
	if len(name) > 90 {
		name = name[:90]
	}
	item := mediaBookmark{Name: string(name), Position: hit.At, End: end, Item: hit.Episode}
	if data, err := json.Marshal(item); err != nil || len(data) >= bookmarkRecordLimit {
		return mediaBookmark{}, fmt.Errorf("this item has too much metadata to save as a moment")
	}
	item.File = rand.Text() + ".json"
	return item, writeStateJSON(filepath.Join(dir, item.File), item, false)
}
