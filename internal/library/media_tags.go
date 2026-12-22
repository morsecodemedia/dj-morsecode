package library

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

// IndexTags fills in tags when ffprobe is available. Unreadable tags leave the
// existing path and filename available for browsing and playback.
func IndexTags(ctx context.Context, items []source.MediaItem) {
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		return
	}
	for index := range items {
		if ctx.Err() != nil {
			return
		}
		item := &items[index]
		timeout, cancel := context.WithTimeout(ctx, 3*time.Second)
		data, err := exec.CommandContext(timeout, probe, "-v", "error", "-show_entries",
			"format_tags=artist,album_artist,album,title,disc,track", "-of", "json", item.Ref.URI).Output()
		cancel()
		if err != nil {
			continue
		}
		var result struct {
			Format struct{ Tags map[string]string }
		}
		if json.Unmarshal(data, &result) != nil {
			continue
		}
		for key, value := range result.Format.Tags {
			value = strings.TrimSpace(value)
			switch strings.ToLower(key) {
			case "artist":
				item.Artist = value
			case "title":
				item.Title = value
			case "album":
				item.Album = value
			case "album_artist":
				item.AlbumArtist = value
			case "disc":
				item.DiscNumber = tagNumber(value)
			case "track":
				item.TrackNumber = tagNumber(value)
			}
		}
	}
}

func tagNumber(value string) int {
	number, _, _ := strings.Cut(value, "/")
	result, _ := strconv.Atoi(strings.TrimSpace(number))
	return max(0, result)
}
