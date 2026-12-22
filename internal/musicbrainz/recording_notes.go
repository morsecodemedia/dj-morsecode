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
		Title        string                 `json:"title"`
		ArtistCredit []artistCreditResponse `json:"artist-credit"`
	} `json:"recording"`
	Work struct {
		Title string `json:"title"`
	} `json:"work"`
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
