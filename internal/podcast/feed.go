package podcast

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type Feed struct {
	URL      string
	Title    string
	Episodes []source.MediaItem
}

const namespace = "https://podcastindex.org/namespace/1.0"

func WebURL(value string, base *url.URL) (*url.URL, error) {
	address, err := url.Parse(strings.TrimSpace(value))
	if err == nil && base != nil {
		address = base.ResolveReference(address)
	}
	if err != nil || address.Hostname() == "" || address.User != nil || (address.Scheme != "http" && address.Scheme != "https") || strings.TrimSpace(value) == "" {
		return nil, errors.New("enter a valid HTTP or HTTPS URL")
	}
	address.Fragment = ""
	return address, nil
}

func get(ctx context.Context, address string, limit int64) ([]byte, *url.URL, error) {
	parsed, err := WebURL(address, nil)
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "DJ-MorseCode/1.0")
	client := &http.Client{Timeout: 12 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		return nil, nil, errors.New("could not reach the publisher")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("publisher returned HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("publisher response is too large")
	}
	return data, response.Request.URL, err
}

func ReadFeed(ctx context.Context, address string) (Feed, error) {
	parsed, err := WebURL(address, nil)
	if err != nil {
		return Feed{}, err
	}
	data, base, err := get(ctx, parsed.String(), 8<<20)
	if err != nil {
		return Feed{}, err
	}
	var doc struct {
		XMLName xml.Name `xml:"rss"`
		Channel struct {
			Title string `xml:"title"`
			Items []struct {
				Title     string `xml:"title"`
				GUID      string `xml:"guid"`
				Published string `xml:"pubDate"`
				Enclosure struct {
					URL  string `xml:"url,attr"`
					Type string `xml:"type,attr"`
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
	if err = xml.Unmarshal(data, &doc); err != nil || strings.TrimSpace(doc.Channel.Title) == "" {
		return Feed{}, errors.New("publisher did not return a valid RSS podcast feed")
	}
	feed := Feed{URL: parsed.String(), Title: strings.TrimSpace(doc.Channel.Title)}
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
		item := source.MediaItem{PublishedAt: published.UTC(), Kind: source.MediaEpisode, Artist: feed.Title, Title: title, Ref: source.ItemRef{
			Source: source.Source{Kind: source.KindPodcast, URI: feed.URL}, ID: id, URI: audio.String(), Name: title,
		}}
		if entry.Chapters.XMLName.Space == namespace && (entry.Chapters.Type == "" || strings.EqualFold(entry.Chapters.Type, "application/json+chapters")) {
			if link, err := WebURL(entry.Chapters.URL, base); err == nil {
				item.ChaptersURL = link.String()
			}
		}
		best := 0
		for _, candidate := range entry.Transcripts {
			if candidate.XMLName.Space != namespace {
				continue
			}
			kind := strings.ToLower(strings.TrimSpace(strings.SplitN(candidate.Type, ";", 2)[0]))
			score := transcriptPriority(kind)
			if link, err := WebURL(candidate.URL, base); err == nil && score > best {
				item.TranscriptURL, item.TranscriptType, best = link.String(), kind, score
			}
		}
		feed.Episodes = append(feed.Episodes, item)
	}
	return feed, nil
}
