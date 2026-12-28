package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

type cachedRadioSchedule struct {
	Checked time.Time
	Data    stationSchedule
}

func scheduleCachePath(address string, week bool) (string, error) {
	root, err := appConfigPath("schedule-cache")
	if err != nil {
		return "", err
	}
	return filepath.Join(root, fmt.Sprintf("%x-%t.json", sha256.Sum256([]byte(address)), week)), nil
}

func fetchStationSchedule(ctx context.Context, address string, week ...bool) (stationSchedule, error) {
	endpoint, err := remote.URL(address, nil)
	if err != nil {
		return stationSchedule{}, err
	}
	weekly := len(week) > 0 && week[0]
	path, pathErr := scheduleCachePath(endpoint.String(), weekly)
	fresh, err := fetchPublisherSchedule(ctx, endpoint.String(), week...)
	if err == nil {
		if pathErr == nil {
			_ = saveStateJSON(path, cachedRadioSchedule{time.Now(), fresh})
		}
		return applyScheduleExceptions(endpoint.String(), fresh, time.Now()), nil
	}
	if pathErr == nil && ctx.Err() != context.Canceled {
		cached, readErr := readOptionalJSON[cachedRadioSchedule](path)
		if readErr == nil && !cached.Checked.IsZero() && time.Since(cached.Checked) <= 7*24*time.Hour {
			cached.Data.CachedAt = cached.Checked
			return applyScheduleExceptions(endpoint.String(), cached.Data, time.Now()), nil
		}
	}
	return stationSchedule{}, err
}
