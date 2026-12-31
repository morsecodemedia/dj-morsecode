package remote

import (
	"crypto/rand"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type StreamRelay struct {
	mu                             sync.RWMutex
	address, route, target, origin string
	authorize                      func(*http.Request) error
	directRadio                    bool
	failureStatus                  int
}

func OpenStreamRelay() (*StreamRelay, func(), error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	relay := &StreamRelay{address: "http://" + listener.Addr().String()}
	server := &http.Server{Handler: http.HandlerFunc(relay.serve), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	return relay, func() { _ = server.Close() }, nil
}

// Address hands mpv a scoped loopback URL. Only the most recently prepared
// enclosure can be requested, and never through a caller-supplied destination.
func (r *StreamRelay) Address(target, origin string) (string, error) {
	return r.AuthorizedAddress(target, origin, nil)
}

// AuthorizedAddress prepares a relay that attaches credentials only to the configured origin.
func (r *StreamRelay) AuthorizedAddress(target, origin string, authorize func(*http.Request) error) (string, error) {
	return r.prepareAddress(target, origin, authorize, false)
}

// DirectRadioAddress relays a public continuous audio stream through the
// application's DNS, redirect, and response checks.
func (r *StreamRelay) DirectRadioAddress(target string) (string, error) {
	return r.prepareAddress(target, "", nil, true)
}

func (r *StreamRelay) prepareAddress(target, origin string, authorize func(*http.Request) error, directRadio bool) (string, error) {
	if r == nil {
		return "", errors.New("media streaming is unavailable")
	}
	u, err := URL(target, nil)
	if err != nil {
		return "", err
	}
	if authorize != nil {
		base, err := URL(origin, nil)
		if err != nil || base.Scheme != u.Scheme || !strings.EqualFold(base.Host, u.Host) {
			return "", errors.New("authenticated stream requires its configured origin")
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.route = "/" + rand.Text()
	r.failureStatus = 0
	r.target, r.origin, r.authorize, r.directRadio = u.String(), origin, authorize, directRadio
	return r.address + r.route, nil
}

// FailureStatus returns the last upstream failure for the currently scoped stream.
func (r *StreamRelay) FailureStatus() int {
	if r == nil {
		return 0
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.failureStatus
}

func (r *StreamRelay) rememberFailure(route string, status int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.route == route {
		r.failureStatus = status
	}
}

func (r *StreamRelay) serve(w http.ResponseWriter, req *http.Request) {
	r.mu.RLock()
	route, target, origin, authorize, directRadio := r.route, r.target, r.origin, r.authorize, r.directRadio
	r.mu.RUnlock()
	if route == "" || req.URL.Path != route || (req.Method != http.MethodGet && req.Method != http.MethodHead) {
		http.NotFound(w, req)
		return
	}
	request, err := http.NewRequestWithContext(req.Context(), req.Method, target, nil)
	if err != nil {
		http.Error(w, "Invalid enclosure", http.StatusBadGateway)
		return
	}
	request.Header.Set("Range", req.Header.Get("Range"))
	request.Header.Set("User-Agent", "DJ-MorseCode/1.0")
	request.Header.Set("Accept-Encoding", "identity")
	if directRadio && req.Header.Get("Icy-Metadata") == "1" {
		request.Header.Set("Icy-Metadata", "1")
	}
	client := client(12*time.Second, origin, true)
	defer client.CloseIdleConnections()
	if authorize != nil {
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		if err := authorize(request); err != nil {
			r.rememberFailure(route, http.StatusUnauthorized)
			http.Error(w, "Could not authorize the audio stream", http.StatusBadGateway)
			return
		}
	}
	resp, err := client.Do(request)
	if err != nil {
		if req.Context().Err() == nil {
			r.rememberFailure(route, http.StatusBadGateway)
		}
		http.Error(w, "Publisher enclosure unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		w.Header().Set("Content-Range", resp.Header.Get("Content-Range"))
		w.WriteHeader(resp.StatusCode)
		return
	}
	contentType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if directRadio && !isDirectRadioContentType(contentType) {
		http.Error(w, "Station did not return a supported direct audio stream", http.StatusBadGateway)
		return
	}
	if (resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent) ||
		(!directRadio && !IsMediaEnclosureType(resp.Header.Get("Content-Type"), true)) {
		r.rememberFailure(route, resp.StatusCode)
		http.Error(w, "Publisher did not return an audio enclosure", http.StatusBadGateway)
		return
	}
	for _, key := range []string{"Content-Type", "Content-Range", "Accept-Ranges", "Content-Length"} {
		if value := resp.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	if directRadio {
		for _, key := range []string{"Icy-Metaint", "Icy-Name", "Icy-Genre", "Icy-Br"} {
			if value := resp.Header.Get(key); value != "" {
				w.Header().Set(key, value)
			}
		}
	}
	w.WriteHeader(resp.StatusCode)
	if req.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}

func isDirectRadioContentType(contentType string) bool {
	switch contentType {
	case "audio/mpeg", "audio/mp3", "audio/aac", "audio/aacp", "audio/ogg", "application/ogg", "audio/opus", "audio/flac", "audio/x-flac", "audio/wav", "audio/x-wav":
		return true
	default:
		return false
	}
}

// IsMediaEnclosureType accepts direct media and legacy binary responses.
// Playlist responses are excluded because they name further resource URLs.
func IsMediaEnclosureType(header string, allowMP4Video bool) bool {
	if strings.TrimSpace(header) == "" {
		return true
	}
	mediaType, _, err := mime.ParseMediaType(header)
	if err != nil {
		return false
	}
	switch mediaType {
	case "audio/mpegurl", "audio/x-mpegurl", "audio/m3u", "audio/x-m3u", "audio/vnd.apple.mpegurl", "audio/scpls", "audio/x-scpls":
		return false
	case "application/octet-stream", "application/ogg":
		return true
	case "video/mp4":
		return allowMP4Video
	default:
		return strings.HasPrefix(mediaType, "audio/")
	}
}
