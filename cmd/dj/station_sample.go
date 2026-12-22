package main

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

type stationTrackSample struct {
	Artist, Title string
}

func stationTrackSamples(titles []string) []stationTrackSample {
	var samples []stationTrackSample
	for _, raw := range titles {
		artist, title, ok := strings.Cut(raw, " - ")
		artist, title = strings.TrimSpace(artist), strings.TrimSpace(title)
		if !ok || artist == "" || title == "" || slices.ContainsFunc(samples, func(sample stationTrackSample) bool {
			return strings.EqualFold(sample.Artist, artist) && strings.EqualFold(sample.Title, title)
		}) {
			continue
		}
		samples = append(samples, stationTrackSample{artist, title})
	}
	return samples
}

func sampleStationTracks(address, origin string) []stationTrackSample {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil
	}
	request.Header.Set("Icy-MetaData", "1")
	client := remote.Client(10*time.Second, origin)
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	interval, err := strconv.Atoi(response.Header.Get("Icy-MetaInt"))
	if err != nil || interval <= 0 || interval > 1<<20 {
		return nil
	}
	return stationTrackSamples(readICYTitles(io.LimitReader(response.Body, 1<<20), int64(interval)))
}

func readICYTitles(r io.Reader, interval int64) []string {
	var titles []string
	var size [1]byte
	for len(titles) < 8 {
		if _, err := io.CopyN(io.Discard, r, interval); err != nil {
			break
		}
		if _, err := io.ReadFull(r, size[:]); err != nil {
			break
		}
		metadata := make([]byte, int(size[0])*16)
		if _, err := io.ReadFull(r, metadata); err != nil {
			break
		}
		_, value, found := strings.Cut(string(metadata), "StreamTitle='")
		if !found {
			continue
		}
		value, _, _ = strings.Cut(value, "';")
		value = cleanStationName(strings.ToValidUTF8(value, "�"))
		if value != "" && !slices.Contains(titles, value) {
			titles = append(titles, value)
		}
	}
	return titles
}
