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

// ReadTags fills in embedded tags when ffprobe can read the file.
func ReadTags(ctx context.Context, item *source.MediaItem) bool {
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		return false
	}
	timeout, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	data, err := exec.CommandContext(timeout, probe, "-v", "error", "-show_entries",
		"format=duration:format_tags=artist,album_artist,album,title,disc,track,genre,isrc,musicbrainz_trackid", "-of", "json", item.Ref.URI).Output()
	if err != nil {
		return false
	}
	var result struct {
		Format struct {
			Tags     map[string]string
			Duration string
		}
	}
	if json.Unmarshal(data, &result) != nil {
		return false
	}
	if seconds, err := strconv.ParseFloat(result.Format.Duration, 64); err == nil && seconds > 0 && seconds < 1e8 {
		item.Duration = time.Duration(seconds * float64(time.Second))
	}
	for key, value := range result.Format.Tags {
		value = strings.TrimSpace(value)
		switch strings.ToLower(key) {
		case "genre":
			item.Genre = value
		case "isrc":
			item.ISRC = value
		case "musicbrainz_trackid":
			item.RecordingID = value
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
	return true
}

func tagNumber(value string) int {
	number, _, _ := strings.Cut(value, "/")
	result, _ := strconv.Atoi(strings.TrimSpace(number))
	return max(0, result)
}
