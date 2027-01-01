package podcast

import (
	"context"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPublisherFeedResolvesEpisodeAndTimedTranscript(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed":
			_, _ = io.WriteString(w, `<rss xmlns:podcast="https://podcastindex.org/namespace/1.0"><channel><title>Show</title>
     <item><title>Episode</title><guid>episode-1</guid><enclosure url="/episode.mp3" type="audio/mpeg"/>
     <podcast:transcript url="/captions.vtt" type="text/vtt"/></item>
     <item><title>Duplicate</title><guid>episode-1</guid><enclosure url="/duplicate.mp3" type="audio/mpeg"/></item>
     <item><title>Video</title><enclosure url="/video.mp4" type="video/mp4"/></item>
    </channel></rss>`)
		case "/captions.vtt":
			_, _ = io.WriteString(w, "WEBVTT\n\n00:01.000 --> 00:03.000\n<v Host>Hello.\n\n00:04.250 --> 00:08.000\nSecond cue.\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	feed, err := ReadFeed(context.Background(), server.URL+"/feed")
	if err != nil || len(feed.Episodes) != 1 {
		t.Fatalf("feed: %+v %v", feed, err)
	}
	item := feed.Episodes[0]
	if item.Ref.ID != "episode-1" || item.Ref.URI != server.URL+"/episode.mp3" {
		t.Fatalf("episode: %+v", item)
	}
	transcript, err := ReadTranscript(context.Background(), item)
	if err != nil || !transcript.Timed || len(transcript.Cues) != 2 || transcript.Cues[0].Text != "Hello." || transcript.Cues[0].Speaker != "Host" || transcript.Cues[1].Start != 4250*time.Millisecond {
		t.Fatalf("transcript: %+v %v", transcript, err)
	}
}

func TestRefreshFeedReusesCachedEpisodesOnNotModified(t *testing.T) {
	var conditional atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"fixture-v1"` {
			conditional.Store(true)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"fixture-v1"`)
		_, _ = io.WriteString(w, `<rss><channel><title>Show</title><item><title>Episode</title><guid>one</guid><enclosure url="/episode.mp3" type="audio/mpeg"/></item></channel></rss>`)
	}))
	defer server.Close()
	feed, err := ReadFeed(context.Background(), server.URL)
	if err != nil || len(feed.Episodes) != 1 {
		t.Fatalf("initial feed: %+v %v", feed, err)
	}
	refreshed, err := RefreshFeed(context.Background(), server.URL, feed)
	if err != nil || !conditional.Load() || len(refreshed.Episodes) != 1 || refreshed.Episodes[0].Ref.ID != "one" {
		t.Fatalf("conditional refresh: %+v %v", refreshed, err)
	}
}

func TestTranscriptFallsBackAndCanChangeVersions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			_, _ = io.WriteString(w, `<rss xmlns:podcast="https://podcastindex.org/namespace/1.0"><channel><title>Show</title>
				<item><title>Episode</title><guid>e</guid><enclosure url="/ep.mp3" type="audio/mpeg"/>
				<podcast:transcript url="/plain" type="text/plain"/>
				<podcast:transcript url="/broken" type="text/vtt"/>
				<podcast:transcript url="/timed" type="application/json"/>
				<podcast:transcript url="/empty" type="application/x-subrip"/>
				</item></channel></rss>`)
		case "/broken":
			http.NotFound(w, r)
		case "/empty":
			_, _ = io.WriteString(w, "No valid cue timing")
		case "/timed":
			_, _ = io.WriteString(w, `{"segments":[{"startTime":7,"body":"Timed version"}]}`)
		case "/plain":
			_, _ = io.WriteString(w, "Plain version")
		}
	}))
	defer server.Close()
	feed, err := ReadFeed(t.Context(), server.URL)
	if err != nil || len(feed.Episodes) != 1 {
		t.Fatalf("feed: %+v %v", feed, err)
	}
	item := feed.Episodes[0]
	if versions := TranscriptVersions(item); len(versions) != 4 || versions[0].Type != "text/vtt" {
		t.Fatalf("versions: %+v", versions)
	}
	timed, version, err := ReadTranscriptVersion(t.Context(), item, 0)
	if err != nil || version != 2 || !timed.Timed || len(timed.Cues) != 1 || timed.Cues[0].Start != 7*time.Second {
		t.Fatalf("fallback: %+v, %d, %v", timed, version, err)
	}
	plain, version, err := ReadTranscriptVersion(t.Context(), item, 3)
	if err != nil || version != 3 || plain.Timed || len(plain.Cues) != 1 || plain.Cues[0].Text != "Plain version" {
		t.Fatalf("alternate: %+v, %d, %v", plain, version, err)
	}
}

func TestPublisherRSSRejectsTrailingDocuments(t *testing.T) {
	var doc struct {
		XMLName xml.Name `xml:"rss"`
	}
	if err := decodePublisherRSS([]byte("<rss/> <!-- ok -->\n"), &doc); err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{"<rss/>", "junk", "<unclosed"} {
		if err := decodePublisherRSS([]byte("<rss/>"+extra), &doc); err == nil {
			t.Fatalf("accepted trailing RSS data %q", extra)
		}
	}
}
