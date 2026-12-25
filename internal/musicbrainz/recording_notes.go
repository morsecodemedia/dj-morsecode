package musicbrainz

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
)

type recordingRelationship struct {
	Type       string   `json:"type"`
	Direction  string   `json:"direction"`
	Attributes []string `json:"attributes"`
	Artist     struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"artist"`
	Place struct {
		Name string `json:"name"`
	} `json:"place"`
	Recording struct {
		ID           string                 `json:"id"`
		Title        string                 `json:"title"`
		ArtistCredit []artistCreditResponse `json:"artist-credit"`
	} `json:"recording"`
	Work struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	} `json:"work"`
}

func recordingCredits(recording Recording) []metadata.RecordingCredit {
	var result []metadata.RecordingCredit
	add := func(name, id, role string) {
		name = strings.TrimSpace(name)
		if name == "" || id == "" {
			return
		}
		credit := metadata.RecordingCredit{Name: name, Role: role, URL: "https://musicbrainz.org/artist/" + url.PathEscape(id)}
		if !slices.Contains(result, credit) {
			result = append(result, credit)
		}
	}
	for i := 1; i < len(recording.artistCredits); i++ {
		credit := recording.artistCredits[i]
		name := credit.Name
		if name == "" {
			name = credit.Artist.Name
		}
		role := "Credited artist"
		if strings.Contains(strings.ToLower(recording.artistCredits[i-1].JoinPhrase), "feat") {
			role = "Featured artist"
		}
		add(name, credit.Artist.ID, role)
	}
	roles := map[string]string{
		"producer": "Producer", "vocal": "Vocals", "instrument": "Instrument",
		"performer": "Performer", "engineer": "Engineer", "mix": "Mixing", "remixer": "Remixer",
	}
	for _, relation := range recording.relationships {
		role := roles[relation.Type]
		if relation.Direction != "backward" || role == "" {
			continue
		}
		if len(relation.Attributes) > 0 {
			role += " (" + strings.Join(relation.Attributes, ", ") + ")"
		}
		add(relation.Artist.Name, relation.Artist.ID, role)
	}
	return result
}

func recordingNotes(recording Recording) []metadata.TrackNote {
	if recording.ID == "" {
		return nil
	}
	type rankedNote struct {
		text string
		rank int
	}
	var ranked []rankedNote
	for _, relationship := range recording.relationships {
		text, rank := relationship.note(recording.artistCredits)
		if text != "" {
			ranked = append(ranked, rankedNote{text, rank})
		}
	}
	slices.SortFunc(ranked, func(a, b rankedNote) int {
		if order := cmp.Compare(a.rank, b.rank); order != 0 {
			return order
		}
		return cmp.Compare(a.text, b.text)
	})
	sourceURL := "https://musicbrainz.org/recording/" + url.PathEscape(recording.ID)
	var notes []metadata.TrackNote
	for _, item := range ranked {
		note := metadata.TrackNote{Text: item.text, Source: "MusicBrainz", URL: sourceURL}
		if !slices.Contains(notes, note) {
			notes = append(notes, note)
		}
	}
	return notes
}

func (relation recordingRelationship) note(credits []artistCreditResponse) (string, int) {
	switch relation.Type {
	case "samples material":
		if title := strings.TrimSpace(relation.Recording.Title); relation.Direction == "forward" && title != "" {
			if artist := artistCreditName(relation.Recording.ArtistCredit); artist != "" {
				return fmt.Sprintf("This track samples “%s” by %s.", title, artist), 0
			}
			return fmt.Sprintf("This track samples “%s.”", title), 0
		}
	case "performance":
		if title := strings.TrimSpace(relation.Work.Title); relation.Direction == "forward" &&
			slices.Contains(relation.Attributes, "cover") && title != "" {
			return fmt.Sprintf("This recording is a cover of “%s.”", title), 1
		}
	case "vocal", "instrument", "performer":
		if relation.Direction != "backward" || relation.Artist.ID == "" || len(credits) == 0 ||
			slices.ContainsFunc(credits, func(credit artistCreditResponse) bool { return credit.Artist.ID == relation.Artist.ID }) {
			break
		}
		if name := strings.TrimSpace(relation.Artist.Name); name != "" {
			if relation.Type == "vocal" {
				return name + " contributed vocals to this track.", 2
			}
			return name + " performed on this recording.", 2
		}
	case "recorded at":
		if place := strings.TrimSpace(relation.Place.Name); relation.Direction == "backward" && place != "" {
			return fmt.Sprintf("Part of this recording was made at %s.", place), 3
		}
	}
	return "", 0
}

func recordingConnections(recording Recording) []metadata.RecordingConnection {
	var result []metadata.RecordingConnection
	for _, relation := range recording.relationships {
		entry := metadata.RecordingConnection{Provider: "MusicBrainz"}
		switch relation.Type {
		case "samples material", "remix", "remaster", "edit", "live performance":
			entry.Name = relation.Recording.Title
			entry.Artist = artistCreditName(relation.Recording.ArtistCredit)
			entry.Relation = relation.Type
			if relation.Direction == "backward" {
				entry.Relation += " (reverse relationship)"
			}
			if relation.Recording.ID != "" {
				entry.URL = "https://musicbrainz.org/recording/" + url.PathEscape(relation.Recording.ID)
			}
		case "performance":
			if relation.Direction != "forward" || !slices.Contains(relation.Attributes, "cover") {
				continue
			}
			entry.Name, entry.Relation = relation.Work.Title, "cover of"
			if relation.Work.ID != "" {
				entry.URL = "https://musicbrainz.org/work/" + url.PathEscape(relation.Work.ID)
			}
		}
		if entry.Name != "" && entry.URL != "" && !slices.Contains(result, entry) {
			result = append(result, entry)
		}
		if len(result) == 40 {
			break
		}
	}
	return result
}
