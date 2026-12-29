package lrclib

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/lyrics"
	"github.com/morsecodemedia/dj-morsecode/internal/music"
)

type RadioMatch struct {
	Content        string
	Timed, Missing bool
	RecordID       int
	Reason         string
}

var broadcastPunctuation = strings.NewReplacer(
	"’", "'", "‘", "'", "“", "\"", "”", "\"", "–", "-", "—", "-", "−", "-",
)

func radioIdentity(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(broadcastPunctuation.Replace(value)), " "))
}

// FindRadioLyrics first uses publisher album evidence to constrain the result set.
// It retries with normalized typography and a broader search only on a clean miss.
func (c *Client) FindRadioLyrics(ctx context.Context, artist, title, album string, duration time.Duration) (RadioMatch, error) {
	return c.FindPreferredRadioLyrics(ctx, artist, title, album, duration, 0)
}

func (c *Client) FindPreferredRadioLyrics(ctx context.Context, artist, title, album string, duration time.Duration, preferred int) (RadioMatch, error) {
	artist, title, album = broadcastPunctuation.Replace(artist), broadcastPunctuation.Replace(title), broadcastPunctuation.Replace(album)
	results, err := c.search(ctx, artist, title, album)
	if err != nil {
		return RadioMatch{}, err
	}
	matchPreferred := func(results []Result) RadioMatch {
		if preferred > 0 {
			for _, result := range results {
				if result.ID == preferred {
					if choice := MatchRadioLyrics([]Result{result}, artist, title, album, duration); choice.Content != "" {
						choice.RecordID = result.ID
						choice.Reason = "reviewed LRCLIB record matched"
						return choice
					}
					break
				}
			}
		}
		return MatchRadioLyrics(results, artist, title, album, duration)
	}
	match := matchPreferred(results)
	if album != "" && match.Content == "" {
		results, err = c.search(ctx, artist, title, "")
		if err != nil {
			return RadioMatch{}, err
		}
		match = matchPreferred(results)
	}
	return match, nil
}

// MatchRadioLyrics requires recording evidence to use provider timestamps. For
// an exact artist/title without enough version evidence, use consistent plain text.
func MatchRadioLyrics(results []Result, artist, title, album string, duration time.Duration) RadioMatch {
	artist, title, album = radioIdentity(artist), radioIdentity(title), radioIdentity(album)
	if artist == "" || title == "" {
		return RadioMatch{}
	}
	type candidate struct {
		text, synced string
		album        bool
		diff, length time.Duration
		cues         []music.Cue
		id           int
	}
	var candidates []candidate
	for _, result := range results {
		if result.Instrumental || radioIdentity(result.ArtistName) != artist || radioIdentity(result.TrackName) != title {
			continue
		}
		matchAlbum := album != "" && radioIdentity(result.AlbumName) == album
		if album != "" && strings.TrimSpace(result.AlbumName) != "" && !matchAlbum {
			continue
		}
		length := result.Duration
		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 || length > 24*60*60 {
			continue
		}
		trackDuration := time.Duration(length * float64(time.Second))
		delta := (trackDuration - duration).Abs()
		if duration > 0 && trackDuration > 0 && delta > durationTolerance {
			continue
		}
		parsed := lyrics.FromString(result.SyncedLyrics)
		text := strings.TrimSpace(result.PlainLyrics)
		if text == "" {
			text = parsed.Lyrics
		}
		if text == "" {
			continue
		}
		item := candidate{text: text, album: matchAlbum, diff: delta, length: trackDuration, id: result.ID}
		if len(parsed.Timeline) > 0 {
			item.synced = result.SyncedLyrics
			item.cues = parsed.Timeline
		}
		candidates = append(candidates, item)
	}
	if slices.ContainsFunc(candidates, func(c candidate) bool { return c.album }) {
		candidates = slices.DeleteFunc(candidates, func(c candidate) bool { return !c.album })
	}
	if len(candidates) == 0 {
		return RadioMatch{Missing: true, Reason: "no compatible provider record"}
	}

	if duration > 0 {
		nearest := durationTolerance + time.Second
		for _, candidate := range candidates {
			if candidate.length > 0 {
				nearest = min(nearest, candidate.diff)
			}
		}
		if nearest <= 2*time.Second {
			candidates = slices.DeleteFunc(candidates, func(c candidate) bool {
				return c.length == 0 || c.diff > nearest+time.Second
			})
		}
	}
	wantText := radioIdentity(candidates[0].text)
	for _, candidate := range candidates[1:] {
		if radioIdentity(candidate.text) != wantText {
			return RadioMatch{Reason: "matching titles have conflicting lyrics"}
		}
	}
	var best candidate
	for _, candidate := range candidates {
		if candidate.synced == "" || candidate.length <= 0 || (!candidate.album && duration <= 0) {
			continue
		}
		if best.synced == "" || duration > 0 && candidate.diff < best.diff {
			best = candidate
		}
	}
	if best.synced != "" {
		for _, candidate := range candidates {
			if len(candidate.cues) > 0 && !similarCueTiming(best.cues, candidate.cues) {
				return RadioMatch{Content: candidates[0].text, Reason: "matching versions disagree on cue timing"}
			}
			// Without a station duration, multiple lengths on the published
			// album still leave the recording version uncertain.
			if duration <= 0 && candidate.length > 0 && (candidate.length-best.length).Abs() > 2*time.Second {
				return RadioMatch{Content: candidates[0].text, Reason: "matching album versions have different lengths"}
			}
		}
		return RadioMatch{Content: best.synced, Timed: true, RecordID: best.id, Reason: "timed version matched"}
	}
	return RadioMatch{Content: candidates[0].text, Reason: "timed version unconfirmed"}
}

func similarCueTiming(a, b []music.Cue) bool {
	// Some copies omit instrumental break markers. Compare lyric starts only.
	onlyLyrics := func(cues []music.Cue) []time.Duration {
		var starts []time.Duration
		for _, cue := range cues {
			if cue.Type == music.CueLyric {
				starts = append(starts, cue.Time)
			}
		}
		return starts
	}
	first, second := onlyLyrics(a), onlyLyrics(b)
	return slices.EqualFunc(first, second, func(a, b time.Duration) bool {
		return (a - b).Abs() <= 2*time.Second
	})
}
