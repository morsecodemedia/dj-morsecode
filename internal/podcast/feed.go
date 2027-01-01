package podcast

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const currentFeedVersion = 2

type Feed struct {
	Version     int `json:",omitempty"`
	URL         string
	Title       string
	Episodes    []source.MediaItem
	ETag        string `json:",omitempty"`
	Modified    string `json:",omitempty"`
	FetchedFrom string `json:",omitempty"`
}

const namespace = "https://podcastindex.org/namespace/1.0"

func WebURL(value string, base *url.URL) (*url.URL, error) {
	return remote.URL(value, base)
}

func get(ctx context.Context, address, origin string, limit int64) ([]byte, *url.URL, error) {
	data, response, err := fetchPublisher(ctx, address, origin, limit, Feed{})
	if err != nil {
		return nil, nil, err
	}
	return data, response.Request.URL, nil
}

func fetchPublisher(ctx context.Context, address, origin string, limit int64, cached Feed) ([]byte, *http.Response, error) {
	parsed, err := WebURL(address, nil)
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "DJ-MorseCode/1.0")
	if cached.ETag != "" {
		req.Header.Set("If-None-Match", cached.ETag)
	}
	if cached.Modified != "" {
		req.Header.Set("If-Modified-Since", cached.Modified)
	}
	client := remote.Client(12*time.Second, origin)
	defer client.CloseIdleConnections()
	response, err := client.Do(req)
	if err != nil {
		return nil, nil, errors.New("could not reach the publisher")
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotModified && cached.URL != "" {
		return nil, response, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("publisher returned HTTP %d", response.StatusCode)
	}
	data, err := remote.ReadLimit(response.Body, limit)
	return data, response, err
}

func ReadFeed(ctx context.Context, address string) (Feed, error) {
	return RefreshFeed(ctx, address, Feed{})
}

func RefreshFeed(ctx context.Context, address string, cached Feed) (Feed, error) {
	return refreshFeed(ctx, address, cached, false)
}

func RefreshPublicFeed(ctx context.Context, address string, cached Feed) (Feed, error) {
	return refreshFeed(ctx, address, cached, true)
}

func refreshFeed(ctx context.Context, address string, cached Feed, publicOnly bool) (Feed, error) {
	parsed, err := WebURL(address, nil)
	if err != nil {
		return Feed{}, err
	}
	if cached.URL != parsed.String() || cached.Version != currentFeedVersion {
		cached = Feed{}
	}
	origin := parsed.String()
	if publicOnly {
		origin = ""
	}
	data, response, err := fetchPublisher(ctx, parsed.String(), origin, 8<<20, cached)
	if err != nil {
		return Feed{}, err
	}
	if response.StatusCode == http.StatusNotModified {
		return cached, nil
	}
	base := response.Request.URL

	var doc struct {
		XMLName xml.Name `xml:"rss"`
		Channel struct {
			Title string `xml:"title"`
			Items []struct {
				Title     string `xml:"title"`
				GUID      string `xml:"guid"`
				Published string `xml:"pubDate"`
				Enclosure struct {
					Length string `xml:"length,attr"`
					URL    string `xml:"url,attr"`
					Type   string `xml:"type,attr"`
				} `xml:"enclosure"`
				Chapters struct {
					XMLName xml.Name
					URL     string `xml:"url,attr"`
					Type    string `xml:"type,attr"`
				} `xml:"chapters"`
				Transcripts []struct {
					XMLName xml.Name
					URL     string `xml:"url,attr"`
					Type    string `xml:"type,attr"`
				} `xml:"transcript"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err = decodePublisherRSS(data, &doc); err != nil || strings.TrimSpace(doc.Channel.Title) == "" {
		return Feed{}, errors.New("publisher did not return a valid RSS podcast feed")
	}
	feed := Feed{Version: currentFeedVersion, URL: parsed.String(), Title: strings.TrimSpace(doc.Channel.Title), ETag: response.Header.Get("ETag"), Modified: response.Header.Get("Last-Modified")}
	seen := make(map[string]bool)
	for _, entry := range doc.Channel.Items {
		title := strings.TrimSpace(entry.Title)
		audio, err := WebURL(entry.Enclosure.URL, base)
		mime := strings.ToLower(entry.Enclosure.Type)
		if title == "" || err != nil || (mime != "" && mime != "application/octet-stream" && !strings.HasPrefix(mime, "audio/")) {
			continue
		}
		id := strings.TrimSpace(entry.GUID)
		if id == "" {
			id = audio.String()
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		published, _ := mail.ParseDate(strings.TrimSpace(entry.Published))
		length, _ := strconv.ParseInt(strings.TrimSpace(entry.Enclosure.Length), 10, 64)
		item := source.MediaItem{EnclosureBytes: max(0, length), PublishedAt: published.UTC(), Kind: source.MediaEpisode, Artist: feed.Title, Title: title, Ref: source.ItemRef{
			Source: source.Source{Kind: source.KindPodcast, URI: feed.URL}, ID: id, URI: audio.String(), Name: title,
		}}
		if entry.Chapters.XMLName.Space == namespace && (entry.Chapters.Type == "" || strings.EqualFold(entry.Chapters.Type, "application/json+chapters")) {
			if link, err := WebURL(entry.Chapters.URL, base); err == nil {
				item.ChaptersURL = link.String()
			}
		}
		var links []source.TranscriptLink
		for _, candidate := range entry.Transcripts {
			if candidate.XMLName.Space != namespace {
				continue
			}
			kind := transcriptMediaType(candidate.Type)
			if link, err := WebURL(candidate.URL, base); err == nil && transcriptPriority(kind) > 0 {
				entry := source.TranscriptLink{URL: link.String(), Type: kind}
				if !slices.Contains(links, entry) {
					links = append(links, entry)
				}
			}
		}
		slices.SortStableFunc(links, func(a, b source.TranscriptLink) int {
			return transcriptPriority(b.Type) - transcriptPriority(a.Type)
		})
		if len(links) > 0 {
			item.TranscriptURL, item.TranscriptType = links[0].URL, links[0].Type
			copy(item.TranscriptAlternates[:], links[1:])
		}
		feed.Episodes = append(feed.Episodes, item)
	}
	return feed, nil
}

func decodePublisherRSS(data []byte, document any) error {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(document); err != nil {
		return err
	}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch value := token.(type) {
		case xml.Comment, xml.ProcInst:
			continue
		case xml.CharData:
			if len(bytes.TrimSpace(value)) == 0 {
				continue
			}
		}
		return errors.New("unexpected data after the RSS document")
	}
}
