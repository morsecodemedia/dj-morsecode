package mpv

import (
	"encoding/json"
	"net"
	"testing"
	"time"
)

func TestClientCorrelatesRepliesAndRedirects(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	c := newClient(client, time.Second)
	go func() {
		decoder := json.NewDecoder(server)
		encoder := json.NewEncoder(server)
		var req struct {
			ID int64 `json:"request_id"`
		}
		if decoder.Decode(&req) != nil {
			return
		}
		_ = encoder.Encode(map[string]any{"event": "start-file", "playlist_entry_id": 1})
		_ = encoder.Encode(map[string]any{"request_id": req.ID, "error": "success", "data": map[string]int{"playlist_entry_id": 7}})
		if decoder.Decode(&req) != nil {
			return
		}
		_ = encoder.Encode(map[string]any{"event": "end-file", "reason": "redirect", "playlist_entry_id": 7, "playlist_insert_id": 8, "playlist_insert_num_entries": 2})
		_ = encoder.Encode(map[string]any{"request_id": req.ID - 1, "error": "success"})
		_ = encoder.Encode(map[string]any{"request_id": req.ID, "error": "success", "data": []map[string]any{{"id": 9, "playing": true}}})
	}()
	id, err := c.Load("fixture")
	if err != nil || id != 7 {
		t.Fatalf("load entry: %d, %v", id, err)
	}
	entry, root, err := c.PlayingEntry()
	if err != nil || entry.ID != 9 || root != 7 {
		t.Fatalf("playing entry: %+v root=%d err=%v", entry, root, err)
	}
}

func TestClientRecoversAfterReadDeadline(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	c := newClient(client, 30*time.Millisecond)
	go func() {
		decoder := json.NewDecoder(server)
		encoder := json.NewEncoder(server)
		var req struct {
			ID int64 `json:"request_id"`
		}
		if decoder.Decode(&req) != nil || decoder.Decode(&req) != nil {
			return
		}
		_ = encoder.Encode(map[string]any{"request_id": req.ID - 1, "error": "success", "data": 14})
		_ = encoder.Encode(map[string]any{"request_id": req.ID, "error": "success", "data": 60})
	}()
	if _, err := c.Volume(); err == nil {
		t.Fatal("expected timeout")
	}
	time.Sleep(time.Until(c.retryAfter))
	if volume, err := c.Volume(); err != nil || volume != 60 {
		t.Fatalf("volume=%v err=%v", volume, err)
	}
}
