package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type downloadResume struct {
	ETag string
	URL  string
}

func strongDownloadETag(value string) bool {
	return len(value) > 2 && value[0] == '"' && value[len(value)-1] == '"' &&
		!strings.ContainsAny(value[1:len(value)-1], "\r\n\"")
}

func downloadPodcastFile(ctx context.Context, item source.MediaItem, path string, progress *downloadProgress, replacement ...os.FileInfo) error {
	address, err := remote.URL(item.Ref.URI, nil)
	if err != nil {
		return err
	}
	partial := path + ".partial"
	marker := partial + ".json"
	var offset, partialSize int64
	resume, _ := readOptionalJSON[downloadResume](marker)
	if info, err := os.Lstat(partial); err == nil {
		if !info.Mode().IsRegular() {
			return offlineReviewError("invalid podcast partial file")
		}
		partialSize = info.Size()
		if resume.URL == address.String() && strongDownloadETag(resume.ETag) {
			offset = partialSize
		}
	}
	client := remote.Client(0, item.Ref.Source.URI)
	defer client.CloseIdleConnections()
	request := func(start int64) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept-Encoding", "identity")
		if start > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", start))
			req.Header.Set("If-Range", resume.ETag)
		}
		return client.Do(req)
	}
	res, err := request(offset)
	if err != nil {
		return errors.New("could not download from publisher")
	}
	total := res.ContentLength
	if offset > 0 {
		total = resumedDownloadSize(res, offset, resume.ETag)
		if total < 0 {
			offset = 0
			if res.StatusCode == http.StatusPartialContent || res.StatusCode == http.StatusRequestedRangeNotSatisfiable {
				res.Body.Close()
				res, err = request(0)
				if err != nil {
					return errors.New("could not restart download from publisher")
				}
			}
			total = res.ContentLength
		}
	}
	defer res.Body.Close()
	if (offset == 0 && res.StatusCode != http.StatusOK) || (offset > 0 && res.StatusCode != http.StatusPartialContent) {
		return offlinePublisherError{res.StatusCode, res.Header.Get("Retry-After")}
	}
	if encoding := strings.TrimSpace(res.Header.Get("Content-Encoding")); encoding != "" && !strings.EqualFold(encoding, "identity") {
		return offlineReviewError("publisher returned encoded audio bytes; a byte-exact offline copy is unavailable")
	}
	if !remote.IsMediaEnclosureType(res.Header.Get("Content-Type"), false) {
		return offlineReviewError("publisher returned a non-audio response")
	}
	usage, err := offlineDiskUsage(filepath.Dir(path))
	if err != nil {
		return err
	}
	limit := min(int64(episodeDownloadLimit), podcastBudget()-usage+partialSize)
	showLimit, err := offlineShowLimit(item.Ref.Source.URI)
	if err != nil {
		return err
	}
	if showLimit > 0 {
		space, err := inspectShowSpace(filepath.Dir(path), item.Ref.Source.URI, path, false)
		if err != nil {
			return err
		}
		limit = min(limit, max(0, showLimit-space.Used))
	}
	if offset >= limit || total > limit {
		return offlineReviewError("episode exceeds the available offline storage")
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if offset == 0 {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		_ = os.Remove(marker)
	}
	file, err := os.OpenFile(partial, flags, 0o600)
	if err != nil {
		return err
	}
	keep := strongDownloadETag(res.Header.Get("ETag"))
	if keep {
		keep = saveStateJSON(marker, downloadResume{ETag: res.Header.Get("ETag"), URL: address.String()}) == nil
	}
	defer func() {
		if !keep {
			_ = os.Remove(partial)
			_ = os.Remove(marker)
		}
	}()
	var writer io.Writer = file
	if progress != nil {
		progress.Written.Store(offset)
		progress.Expected.Store(total)
		writer = io.MultiWriter(file, progress)
	}
	n, copyErr := io.Copy(writer, io.LimitReader(res.Body, limit-offset+1))
	n += offset
	err = errors.Join(copyErr, file.Sync(), file.Close())
	if n > limit || n == 0 {
		keep = false
		return errors.New("episode is empty or exceeds the download size limit")
	}
	if err != nil || ctx.Err() != nil || total >= 0 && n != total {
		if keep {
			return errors.New("download interrupted; retry to resume from the saved partial file")
		}
		return errors.New("download interrupted; the publisher did not provide a reusable validator")
	}
	if err := installEpisodeDownload(partial, path, n, item, replacement...); err != nil {
		return err
	}
	keep = false
	return nil
}

func resumedDownloadSize(response *http.Response, offset int64, tag string) int64 {
	if response.StatusCode != http.StatusPartialContent || response.Header.Get("ETag") != tag {
		return -1
	}
	var start, end, total int64
	value := response.Header.Get("Content-Range")
	count, _ := fmt.Sscanf(value, "bytes %d-%d/%d", &start, &end, &total)
	if count != 3 || value != fmt.Sprintf("bytes %d-%d/%d", start, end, total) ||
		start != offset || end < start || end != total-1 || response.ContentLength >= 0 && response.ContentLength != total-start {
		return -1
	}
	return total
}
