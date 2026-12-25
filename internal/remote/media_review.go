package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

type MediaReview struct {
	Host       string
	Playlist   bool
	References int
}

var playlistURI = regexp.MustCompile(`(?:^|,)URI="([^"]+)"`)

func playlistReferences(content string) []string {
	var references []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if _, attributes, ok := strings.Cut(line, ":"); ok {
				for _, match := range playlistURI.FindAllStringSubmatch(attributes, -1) {
					references = append(references, match[1])
				}
			}
			continue
		}
		if !strings.HasPrefix(strings.ToUpper(content), "[PLAYLIST]") {
			references = append(references, line)
			continue
		}
		if key, address, ok := strings.Cut(line, "="); ok && strings.HasPrefix(strings.ToLower(key), "file") {
			references = append(references, strings.TrimSpace(address))
		}
	}
	return references
}

func playlistMedia(u *url.URL, mime string) bool {
	mime = strings.ToLower(strings.SplitN(mime, ";", 2)[0])
	switch mime {
	case "application/vnd.apple.mpegurl", "application/x-mpegurl", "audio/mpegurl", "audio/x-mpegurl", "audio/x-scpls":
		return true
	}
	if strings.HasPrefix(mime, "audio/") || strings.HasPrefix(mime, "video/") {
		return false
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".m3u", ".m3u8", ".pls":
		return true
	}
	return false
}

// ReviewMedia checks redirect and playlist destinations without reading audio
// bodies. A private origin can be trusted only when explicitly configured.
func ReviewMedia(ctx context.Context, address, trustedOrigin string) (MediaReview, error) {
	initial, err := URL(address, nil)
	if err != nil {
		return MediaReview{}, err
	}
	var trusted *url.URL
	if trustedOrigin != "" {
		trusted, err = URL(trustedOrigin, nil)
		if err != nil || (trusted.Path != "" && trusted.Path != "/") || trusted.RawQuery != "" {
			return MediaReview{}, errors.New("provide a trusted origin as scheme, host, and optional port")
		}
	}
	if trusted != nil && (trusted.Scheme != initial.Scheme || !strings.EqualFold(trusted.Host, initial.Host)) {
		return MediaReview{}, errors.New("the trusted origin must match the entry URL")
	}
	client := Client(6*time.Second, trustedOrigin)
	defer client.CloseIdleConnections()
	seen := make(map[string]bool)
	result := MediaReview{Host: initial.Hostname()}
	var visit func(*url.URL, int) error
	visit = func(target *url.URL, depth int) error {
		if seen[target.String()] {
			return nil
		}
		if depth > 3 || len(seen) >= 32 {
			return errors.New("playlist review exceeds its depth or destination limit")
		}
		seen[target.String()] = true
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, target.String(), nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("could not verify media destination %s: %w", target.Hostname(), err)
		}
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			return fmt.Errorf("media destination %s returned HTTP %d", target.Hostname(), resp.StatusCode)
		}
		if !playlistMedia(resp.Request.URL, resp.Header.Get("Content-Type")) {
			return nil
		}
		result.Playlist = true
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, resp.Request.URL.String(), nil)
		if err != nil {
			return err
		}
		resp, err = client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !playlistMedia(resp.Request.URL, resp.Header.Get("Content-Type")) {
			return errors.New("the publisher did not return a playlist")
		}
		data, err := ReadLimit(resp.Body, 256<<10)
		if err != nil {
			return err
		}
		content := strings.TrimSpace(string(data))
		refs := playlistReferences(content)
		if len(refs) == 0 {
			return errors.New("no verifiable destinations found in the playlist")
		}
		for _, ref := range refs {
			next, err := URL(ref, resp.Request.URL)
			if err != nil {
				return errors.New("playlist contains an unsupported destination")
			}
			if resp.Request.URL.Scheme == "https" && next.Scheme == "http" {
				return errors.New("playlist destination downgrades HTTPS")
			}
			if err := visit(next, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	err = visit(initial, 0)
	result.References = max(0, len(seen)-1)
	return result, err
}
