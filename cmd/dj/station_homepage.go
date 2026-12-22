package main

import (
	"bytes"
	"context"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"golang.org/x/net/html"
)

func searchStationHomepage(ctx context.Context, _, query string) (directoryResults, error) {
	address, err := remote.URL(query, nil)
	if err != nil {
		return directoryResults{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return directoryResults{}, err
	}
	req.Header.Set("User-Agent", directoryUserAgent)
	client := remote.Client(stationProbeTimeout, "")
	defer client.CloseIdleConnections()
	response, err := client.Do(req)
	if err != nil {
		return directoryResults{}, fmt.Errorf("could not open station homepage: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return directoryResults{}, fmt.Errorf("station homepage returned HTTP %d", response.StatusCode)
	}
	kind, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if kind != "" && kind != "text/html" && kind != "application/xhtml+xml" {
		return directoryResults{}, fmt.Errorf("station homepage did not return HTML")
	}
	content, err := remote.ReadLimit(response.Body, 768<<10)
	if err != nil {
		return directoryResults{}, err
	}
	stations, err := homepageStationLinks(content, response.Request.URL)
	return directoryResults{Stations: stations}, err
}

func homepageStationLinks(content []byte, page *url.URL) ([]directoryStation, error) {
	doc, err := html.Parse(bytes.NewReader(content))
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var results []directoryStation
	pageLabel := page.Hostname()
	if head := findHomepageTitle(doc); head != "" {
		pageLabel = head
	}
	add := func(raw, kind, label string, explicitAudio bool) {
		if len(results) >= directoryResultLimit {
			return
		}
		address, err := remote.URL(raw, page)
		if err != nil || !explicitAudio && !homepageAudioLink(address, kind) {
			return
		}
		key := directoryStreamKey(address.String())
		if seen[key] {
			return
		}
		seen[key] = true
		if label == "" {
			label = pageLabel
		}
		results = append(results, directoryStation{
			Name: label, URL: address.String(), Homepage: page.String(), Origin: page.String(), Source: "Station homepage",
		})
	}
	var walk func(*html.Node, bool)
	walk = func(node *html.Node, inAudio bool) {
		if len(results) >= directoryResultLimit {
			return
		}
		if node.Type == html.TextNode {
			for _, part := range strings.Fields(node.Data) {
				raw := strings.Trim(part, `<>()"'.,`)
				if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
					add(raw, "", "", false)
				}
			}
		}
		if node.Type == html.ElementNode {
			switch node.Data {
			case "head", "script", "style", "template":
				return
			}
			inAudio = inAudio || node.Data == "audio"
			var link, kind, label string
			for _, attr := range node.Attr {
				switch attr.Key {
				case "href":
					if node.Data == "a" || node.Data == "link" {
						link = attr.Val
					}
				case "src":
					if node.Data == "audio" || inAudio && node.Data == "source" {
						link = attr.Val
					}
				case "type":
					kind, _, _ = mime.ParseMediaType(attr.Val)
				case "title", "aria-label":
					label = cleanStationName(attr.Val)
				}
			}
			audioSource := node.Data == "audio" || inAudio && node.Data == "source"
			add(link, kind, label, audioSource)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child, inAudio)
		}
	}
	walk(doc, false)
	return results, nil
}

func findHomepageTitle(node *html.Node) string {
	if node.Type == html.ElementNode && node.Data == "title" && node.FirstChild != nil {
		return cleanStationName(node.FirstChild.Data)
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if title := findHomepageTitle(child); title != "" {
			return title
		}
	}
	return ""
}

func homepageAudioLink(address *url.URL, kind string) bool {
	switch kind {
	case "application/vnd.apple.mpegurl", "application/x-mpegurl", "application/xspf+xml", "application/pls+xml":
		return true
	}
	if strings.HasPrefix(kind, "audio/") {
		return true
	}
	switch strings.ToLower(path.Ext(address.Path)) {
	case ".mp3", ".aac", ".ogg", ".opus", ".flac", ".m3u", ".m3u8", ".pls", ".xspf":
		return true
	}
	return false
}
