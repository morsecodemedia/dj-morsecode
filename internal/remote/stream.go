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
	if r == nil {
		return "", errors.New("podcast streaming is unavailable")
	}
	u, err := URL(target, nil)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.route = "/" + rand.Text()
	r.target, r.origin = u.String(), origin
	return r.address + r.route, nil
}

func (r *StreamRelay) serve(w http.ResponseWriter, req *http.Request) {
	r.mu.RLock()
	route, target, origin := r.route, r.target, r.origin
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
	client := client(12*time.Second, origin, true)
	defer client.CloseIdleConnections()
	resp, err := client.Do(request)
	if err != nil {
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
	if (resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent) ||
		(contentType != "" && !strings.HasPrefix(contentType, "audio/") && contentType != "application/octet-stream" && contentType != "video/mp4") {
		http.Error(w, "Publisher did not return an audio enclosure", http.StatusBadGateway)
		return
	}
	for _, key := range []string{"Content-Type", "Content-Range", "Accept-Ranges", "Content-Length"} {
		if value := resp.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if req.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}
