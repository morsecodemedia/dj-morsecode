package podcast

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

type Chapter struct {
	Title string
	Start time.Duration
}

func ReadChapters(ctx context.Context, address, origin string) ([]Chapter, error) {
	data, _, err := get(ctx, address, origin, 2<<20)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Chapters []struct {
			StartTime float64
			Title     string
			Toc       *bool
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, errors.New("invalid publisher chapters")
	}
	var chapters []Chapter
	for _, chapter := range doc.Chapters {
		if !(chapter.StartTime >= 0 && chapter.StartTime < 1e8) || (chapter.Toc != nil && !*chapter.Toc) {
			continue
		}
		title := strings.TrimSpace(chapter.Title)
		if title == "" {
			continue
		}
		chapters = append(chapters, Chapter{Title: title, Start: time.Duration(chapter.StartTime * float64(time.Second))})
	}
	slices.SortStableFunc(chapters, func(a, b Chapter) int { return cmp.Compare(a.Start, b.Start) })
	if len(chapters) == 0 {
		return nil, errors.New("publisher did not provide navigable chapters")
	}
	return chapters, nil
}
