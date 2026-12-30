package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

type publisherCheckTransport struct {
	base   http.RoundTripper
	status int
}

func (t *publisherCheckTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := t.base.RoundTrip(r)
	if err == nil {
		t.status = response.StatusCode
	}
	return response, err
}

func checkRadioPublisher(args []string, out io.Writer) error {
	if len(args) != 3 {
		return fmt.Errorf("use dj radio-publisher-check STATION_ID ARTIST TITLE")
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	i := slices.IndexFunc(stations, func(station radio.Station) bool { return station.ID == args[0] })
	if i < 0 {
		return fmt.Errorf("unknown station ID")
	}
	station := stations[i]
	address, scope, read := radioPublisherAdapter(station, station.StreamURL)
	if read == nil {
		_, err = fmt.Fprintln(out, "No metadata adapter for the configured primary stream.")
		return err
	}
	base := remote.Client(4*time.Second, "")
	defer base.CloseIdleConnections()
	adapter := &publisherCheckTransport{base: base.Transport}
	client := remote.WithBudget(&http.Client{Transport: adapter, Timeout: base.Timeout, CheckRedirect: base.CheckRedirect}, scope)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: args[1], Title: args[2]}
	play, ok := read(ctx, client, address, item, time.Now())
	status := "metadata unreachable or request deferred"
	switch {
	case ok && play.LivePerformance:
		status = "fresh matching play · live version"
	case ok:
		status = "fresh matching play · eligible for recording checks"
	case adapter.status == http.StatusOK:
		status = "metadata reached · no fresh unambiguous matching play"
	case adapter.status != 0:
		status = fmt.Sprintf("metadata publisher returned HTTP %d", adapter.status)
	}
	_, err = fmt.Fprintf(out, "%s · %s\n", scope, status)
	return err
}
