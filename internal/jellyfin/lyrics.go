package jellyfin

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/music"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type lyricLine struct {
	Text  string
	Start *int64
}

func (c *Client) Lyrics(ctx context.Context, item source.MediaItem) (music.Song, error) {
	if !c.owns(item) || item.Kind != source.MediaTrack {
		return music.Song{}, errors.New("lyrics require a track from this Jellyfin account")
	}
	login, err := c.authenticate(ctx)
	if err != nil {
		return music.Song{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/Audio/"+url.PathEscape(item.Ref.ID)+"/Lyrics", nil)
	if err != nil {
		return music.Song{}, errors.New("could not build Jellyfin lyric request")
	}
	req.Header.Set("Authorization", c.authorization(login.AccessToken))
	var result struct {
		Lyrics []lyricLine
		Tracks []struct {
			Type  string
			Lines []lyricLine
		}
	}
	if err := c.readJSON(req, &result); err != nil {
		return music.Song{}, err
	}
	lines := result.Lyrics
	if len(lines) == 0 {
		if i := slices.IndexFunc(result.Tracks, func(track struct {
			Type  string
			Lines []lyricLine
		}) bool { return strings.EqualFold(track.Type, "main") }); i >= 0 {
			lines = result.Tracks[i].Lines
		}
	}
	var text []string
	song := music.Song{Artist: item.Artist, Title: item.Title, Album: item.Album}
	for _, line := range lines {
		text = append(text, line.Text)
		if line.Start != nil && *line.Start >= 0 && *line.Start < 864_000_000_000 {
			song.Timeline = append(song.Timeline, music.Cue{Time: time.Duration(*line.Start) * 100, Text: line.Text})
		}
	}
	song.Lyrics = strings.TrimSpace(strings.Join(text, "\n"))
	slices.SortStableFunc(song.Timeline, func(a, b music.Cue) int { return cmp.Compare(a.Time, b.Time) })
	return song, nil
}
