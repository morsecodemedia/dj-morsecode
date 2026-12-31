package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/jellyfin"
	"github.com/morsecodemedia/dj-morsecode/internal/navidrome"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestBlindBlockJellyfinEligibilityUsesNamedAccountAndGenre(t *testing.T) {
	const user = "11111111111111111111111111111111"
	const item = "22222222222222222222222222222222"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/Users/AuthenticateByName":
			fmt.Fprintf(w, `{"AccessToken":"fixture-token","User":{"Id":%q}}`, user)
		case "/Items":
			query := r.URL.Query()
			if query.Get("UserId") != user || query.Get("IncludeItemTypes") != "Audio" {
				t.Error("remote music query omitted account or item scope")
			}
			fmt.Fprintf(w, `{"Items":[{"Id":%q,"Type":"Audio","Name":"Fixture","Genres":["Jazz","Fusion"]}],"TotalRecordCount":1}`, item)
		default:
			t.Errorf("unexpected library request to %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client, closeClient, err := jellyfin.OpenNamed("sampler", server.URL, "listener", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeClient)
	tracks := readBlindRemoteMusic(t.Context(), client)
	block := scheduleBlindBlock{MusicLibraries: []string{"sampler"}, Genre: "fusion"}
	candidates := blindMusicCandidates(block, tracks)
	if len(candidates) != 1 || candidates[0].Ref.ID != item || !client.Owns(candidates[0]) {
		t.Fatalf("unexpected Jellyfin candidates: %+v", candidates)
	}
}

func TestBlindBlockLoadsOnlyReviewedRemoteLibraries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/search3" || r.URL.Query().Get("apiKey") != "included" {
			t.Errorf("unexpected library request to %s", r.URL.Path)
			http.Error(w, "unexpected fixture request", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"subsonic-response":{"status":"ok","searchResult3":{"song":[{"id":"one","title":"Fixture","genre":"Jazz"},{"id":"one","title":"Fixture","genre":"Jazz"}]}}}`)
	}))
	defer server.Close()
	var libraries []*navidrome.Client
	for _, id := range []string{"included", "excluded"} {
		client, closeClient, err := navidrome.OpenNamed(id, server.URL, id)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(closeClient)
		libraries = append(libraries, client)
	}
	now := time.Now()
	block := scheduleBlindBlock{MusicPercent: 100, MusicLibraries: []string{"included"}, Genre: "jazz"}
	m := model{
		ExtraRemoteLibraries: remoteLibraries{Navidrome: libraries},
		PlaySchedule: playScheduleState{
			Enabled: true, Until: now.Add(time.Hour),
			Slots: []scheduledListen{{Blind: &block, Start: now, End: now.Add(time.Hour)}},
		},
	}
	pending, cmd := m.requestBlindRemoteMusic(now)
	if cmd == nil || !pending.PlaySchedule.BlindRemoteBusy {
		t.Fatal("explicitly configured music block did not request a remote catalog")
	}
	result := cmd().(blindRemoteMusicResult)
	if got := m.receiveBlindRemoteMusic(result); len(got.PlaySchedule.BlindMusic) != 0 {
		t.Fatal("an older request mutated a new schedule")
	}
	loaded := pending.receiveBlindRemoteMusic(result)
	candidates := blindMusicCandidates(block, loaded.PlaySchedule.BlindMusic)
	if loaded.PlaySchedule.BlindRemoteBusy || len(candidates) != 1 || candidates[0].Ref.Source.Kind != source.KindNavidrome ||
		candidates[0].Ref.Source.ID != "included" || loaded.navidromeFor(candidates[0]) != libraries[0] {
		t.Fatalf("unexpected candidates: %+v", candidates)
	}
	_, cmd = loaded.requestBlindRemoteMusic(now)
	if cmd != nil {
		t.Fatal("remote candidates were requested again for the same plan")
	}
	block.MusicLibraries = nil
	if got := blindMusicCandidates(block, loaded.PlaySchedule.BlindMusic); len(got) != 0 {
		t.Fatal("a block without explicit libraries included remote tracks")
	}
}
