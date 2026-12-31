package remote

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStreamRelayReportsOnlyCurrentUpstreamFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	relay, closeRelay, err := OpenStreamRelay()
	if err != nil {
		t.Fatal(err)
	}
	defer closeRelay()
	address, err := relay.Address(server.URL+"/episode", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if relay.FailureStatus() != http.StatusForbidden {
		t.Fatalf("upstream status %d", relay.FailureStatus())
	}
	if _, err := relay.Address(server.URL+"/next", server.URL); err != nil {
		t.Fatal(err)
	}
	if relay.FailureStatus() != 0 {
		t.Fatal("new episode retained the previous failure")
	}
}
