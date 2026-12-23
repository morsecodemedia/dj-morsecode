package main

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

const musicBrainzArtistPrefix = "https://musicbrainz.org/artist/"

var musicBrainzArtistID = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

type artistCreditsView struct {
	Open, Detail    bool
	Request         uint64
	TrackID, Status string
	Index, Offset   int
	Profile         metadata.ArtistContext
}

type artistCreditMsg struct {
	Request uint64
	Profile metadata.ArtistContext
	Status  string
}

func (m model) updateArtistCreditsKey(key string) (tea.Model, tea.Cmd) {
	v := &m.ArtistCredits
	credits := m.TrackContext.Credits
	if key == "esc" {
		if v.Detail {
			v.Detail = false
			v.Request++
		} else {
			v.Open = false
		}
		return m, nil
	}
	if v.Index >= len(credits) {
		return m, nil
	}
	credit := credits[v.Index]
	id, ok := strings.CutPrefix(credit.URL, musicBrainzArtistPrefix)
	valid := ok && musicBrainzArtistID.MatchString(id)
	if v.Detail {
		switch key {
		case "down", "j":
			v.Offset = min(v.Offset+1, max(0, len(m.artistProfileRows(credit))-1))
		case "up", "k":
			v.Offset = max(0, v.Offset-1)
		case "o":
			if valid {
				req := v.Request
				return m, func() tea.Msg {
					var status string
					if err := openInBrowser(musicBrainzArtistPrefix + id); err != nil {
						status = "Could not open the MusicBrainz source."
					}
					return artistCreditMsg{Request: req, Status: status}
				}
			}
		}
		return m, nil
	}
	switch key {
	case "down", "j":
		v.Index = min(v.Index+1, len(credits)-1)
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "enter":
		v.Detail, v.Offset, v.Profile, v.Status = true, 0, metadata.ArtistContext{}, ""
		if valid && m.ArtistProfiles != nil {
			v.Request++
			req, provider := v.Request, m.ArtistProfiles
			v.Status = "Loading MusicBrainz artist…"
			return m, func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
				defer cancel()
				result, ok, err := provider.Contextualize(ctx, metadata.CanonicalTrack{Identifiers: []metadata.Identifier{{Scheme: metadata.IdentifierMusicBrainzArtist, Value: id}}})
				var status string
				if err != nil || !ok {
					status = "MusicBrainz artist profile unavailable."
				}
				return artistCreditMsg{req, result.Artist, status}
			}
		}
	}
	return m, nil
}

func (m model) updateArtistCredit(msg artistCreditMsg) model {
	v := &m.ArtistCredits
	if !v.Open || !v.Detail || v.Request != msg.Request || v.TrackID != m.LastTrack {
		return m
	}
	if msg.Profile.Name != "" {
		v.Profile = msg.Profile
	}
	v.Status = msg.Status
	return m
}

func (m model) artistProfileRows(selected metadata.RecordingCredit) []string {
	v := m.ArtistCredits
	rows := []string{selected.Name, "Credits on " + m.Song.Title}
	var roles []string
	for _, credit := range m.TrackContext.Credits {
		if credit.URL == selected.URL && !slices.Contains(roles, credit.Role) {
			roles = append(roles, credit.Role)
		}
	}
	rows = append(rows, strings.Join(roles, " • "))
	for _, field := range []string{v.Profile.Type, v.Profile.Disambiguation, v.Profile.Area, v.Profile.Begin} {
		if field != "" {
			rows = append(rows, field)
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return rows
}

func (m model) renderArtistCredits() string {
	v := m.ArtistCredits
	credits := m.TrackContext.Credits
	const listFooter = "enter profile • ↑/↓ select • esc back"
	const detailFooter = "o MusicBrainz • ↑/↓ scroll • esc credits"
	count := m.visibleListRows(listFooter, 0)
	index := min(v.Index, max(0, len(credits)-1))
	if v.Detail && len(credits) > 0 {
		rows := m.artistProfileRows(credits[index])
		count := m.visibleListRows(detailFooter, 0)
		start := min(v.Offset, max(0, len(rows)-count))
		return ui.RenderWrappedControls("ARTIST PROFILE", rows[start:min(len(rows), start+count)], m.Width, detailFooter)
	}
	start := min(max(0, index-count/2), max(0, len(credits)-count))
	var rows []string
	for i, credit := range credits[start:min(len(credits), start+count)] {
		row := credit.Name + " • " + credit.Role
		if i+start == index {
			row = "▶ " + row
		}
		rows = append(rows, row)
	}
	return ui.RenderWrappedControls("RECORDING CREDITS", rows, m.Width, listFooter)
}
