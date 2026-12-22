package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCombinedDirectoryDeduplicatesWithAttributionAndPartialFailure(t *testing.T) {
	makeProvider := func(name string, urls ...string) directoryProvider {
		return directoryProvider{
			Name: name, Origin: "https://example.org/" + name, Fields: []string{"name"},
			Search: func(context.Context, string, string) (directoryResults, error) {
				var results directoryResults
				for _, address := range urls {
					results.Stations = append(results.Stations, directoryStation{URL: address})
				}
				return results, nil
			},
		}
	}
	unavailable := makeProvider("offline")
	unavailable.Search = func(context.Context, string, string) (directoryResults, error) {
		return directoryResults{}, errors.New("offline")
	}
	result, err := combineDirectorySearch(t.Context(), []directoryProvider{
		makeProvider("first", "https://EXAMPLE.com:443/live", "https://example.com/listen?quality=high"),
		makeProvider("second", "https://example.com/live#player", "https://example.com/listen?quality=low"),
		unavailable,
	}, "name", "test")
	if err != nil || len(result.Stations) != 3 || result.Stations[0].sources() != "first, second" ||
		result.Stations[0].Origin != "https://example.org/first" || !strings.Contains(result.Notice, "offline unavailable") {
		t.Fatalf("unexpected results %+v, error %v", result, err)
	}
}

func TestOpenStationsFiltersUnsupportedEntries(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"stations":[
			{"name":"Allowed","country":"US","streamURL":"https://example.com/allowed","codec":"flac"},
			{"name":"Offline","country":"US","streamURL":"https://example.com/old","offline":true},
			{"name":"Restricted","country":"US","streamURL":"https://example.com/restricted","restricted":true},
			{"name":"SomaFM","country":"US","streamURL":"https://ice1.somafm.com/stream"}
		]}`)
	}))
	defer server.Close()
	results, err := findOpenStations(t.Context(), server.Client(), server.URL, "country", "US")
	if err != nil || len(results.Stations) != 1 || results.Stations[0].Name != "Allowed" || results.Stations[0].Codec != "flac" {
		t.Fatalf("unexpected results %+v, error %v", results, err)
	}
}
