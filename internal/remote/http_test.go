package remote

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPublicRequestsDoNotFollowRedirectsToOtherPrivatePorts(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("untrusted destination received a request") }))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, target.URL, http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "OK")
	}))
	defer origin.Close()
	client := Client(time.Second, origin.URL)
	defer client.CloseIdleConnections()
	resp, err := client.Get(origin.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp, err = client.Get(origin.URL + "/redirect"); err == nil {
		resp.Body.Close()
		t.Fatal("followed a redirect to an untrusted private origin")
	}
	if _, err := URL("https://user:password@example.test", nil); err == nil {
		t.Fatal("accepted embedded credentials")
	}
	if _, err := ReadLimit(strings.NewReader("123"), 2); err == nil {
		t.Fatal("accepted oversized response")
	}
}

func TestStreamRelayForwardsRangeAndRetiresPreviousURL(t *testing.T) {
	publisher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=1-" {
			t.Error("range was not forwarded")
			return
		}
		w.Header().Set("Content-Range", "bytes 1-2/3")
		w.Header().Set("Content-Type", "audio/mpeg")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.WriteString(w, "bc")
	}))
	defer publisher.Close()
	relay, closeRelay, err := OpenStreamRelay()
	if err != nil {
		t.Fatal(err)
	}
	defer closeRelay()
	address, err := relay.Address(publisher.URL, publisher.URL)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=1-")
	client := http.Client{Timeout: time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || string(body) != "bc" || resp.StatusCode != 206 {
		t.Fatalf("relay result: %d %q %v", resp.StatusCode, body, err)
	}
	_, _ = relay.Address(publisher.URL, publisher.URL)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("retired route returned %d", resp.StatusCode)
	}
	host, _, err := net.SplitHostPort(req.URL.Host)
	if err != nil || host != "127.0.0.1" {
		t.Fatalf("unexpected relay host %q", host)
	}
}

func TestDirectRadioRelayRejectsRestrictedDestinationsAndPlaylists(t *testing.T) {
	relay, closeRelay, err := OpenStreamRelay()
	if err != nil {
		t.Fatal(err)
	}
	defer closeRelay()
	address, err := relay.DirectRadioAddress("http://127.0.0.1:1/radio")
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if isDirectRadioContentType("application/vnd.apple.mpegurl") ||
		isDirectRadioContentType("audio/x-mpegurl") ||
		!isDirectRadioContentType("audio/aac") ||
		!isDirectRadioContentType("application/ogg") {
		t.Fatal("unexpected direct audio MIME policy")
	}
}

func TestMetadataRedirectBudgetAndRequestCancellation(t *testing.T) {
	var redirects atomic.Int32
	received := make(chan struct{})
	released := make(chan struct{})
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(received)
			<-r.Context().Done()
			close(released)
			return
		}
		redirects.Add(1)
		http.Redirect(w, r, "/redirect", http.StatusFound)
	}))
	defer origin.Close()
	client := Client(2*time.Second, origin.URL)
	defer client.CloseIdleConnections()
	if response, err := client.Get(origin.URL + "/redirect"); err == nil {
		response.Body.Close()
		t.Fatal("redirect loop was accepted")
	}
	if count := redirects.Load(); count != 5 {
		t.Fatalf("expected five bounded redirect requests, got %d", count)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin.URL+"/slow", nil)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		resp, err := client.Do(req)
		if resp != nil {
			resp.Body.Close()
		}
		result <- err
	}()
	select {
	case <-received:
	case <-time.After(time.Second):
		t.Fatal("metadata request did not reach the fixture")
	}
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected cancellation: %v", err)
	}
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("publisher request did not release after cancellation")
	}
}
