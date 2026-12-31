package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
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
	if len(args) != 3 && len(args) != 4 {
		return fmt.Errorf("use dj radio-publisher-check STATION_ID ARTIST TITLE [DURATION]")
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
	item := metadata.PlaybackItem{Type: metadata.PlaybackTrack, Artist: args[1], Title: args[2]}
	if len(args) == 4 {
		item.Duration, err = time.ParseDuration(args[3])
		if err != nil || item.Duration <= 0 {
			return fmt.Errorf("provide a positive duration, such as 3m20s")
		}
	}
	return writeEndpointPublisherCheck(out, station, station.StreamURL, item)
}

func checkBackupMetadata(id string, out io.Writer) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	for _, station := range catalog.Stations() {
		if station.ID != id {
			continue
		}
		_, primary, _ := radioPublisherAdapter(station, station.StreamURL)
		primaryURL, _ := url.Parse(station.StreamURL)
		for i, endpoint := range station.Endpoints(radio.StreamPreference{}) {
			_, scope, adapter := radioPublisherAdapter(station, endpoint)
			status := "publisher adapter available"
			backupURL, _ := url.Parse(endpoint)
			differentHost := primaryURL != nil && backupURL != nil && !strings.EqualFold(primaryURL.Hostname(), backupURL.Hostname())
			switch {
			case adapter == nil && primary != "":
				status = "weaker timing evidence than primary"
			case adapter == nil:
				status = "no publisher timing adapter"
			case i > 0 && differentHost && (scope == "kexp-playlist" || scope == "azuracast-radio-lyrics"):
				status = "station-wide timing source; backup metadata unverified"
			case scope != primary && i > 0:
				status = "different publisher timing source"
			}
			if e := endpointBackupEvidence(station, endpoint); e.Samples > 0 {
				status += fmt.Sprintf(" · reviewed %s · %d observations", e.ReviewedAt.Format(time.DateOnly), e.Samples)
				if e.blocksTiming(time.Now()) {
					status += " · plain lyrics only"
				}
			}
			fmt.Fprintf(out, "Endpoint %d · %s\n", i+1, status)
		}
		return nil
	}
	return fmt.Errorf("unknown station ID")
}

func writeEndpointPublisherCheck(out io.Writer, station radio.Station, endpoint string, item metadata.PlaybackItem) error {

	address, scope, read := radioPublisherAdapter(station, endpoint)
	if read == nil {
		_, err := fmt.Fprintln(out, "No metadata adapter for the configured primary stream.")
		return err
	}
	base := remote.Client(4*time.Second, "")
	defer base.CloseIdleConnections()
	adapter := &publisherCheckTransport{base: base.Transport}
	client := remote.WithBudget(&http.Client{Transport: adapter, Timeout: base.Timeout, CheckRedirect: base.CheckRedirect}, scope)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	play, ok := read(ctx, client, address, item, time.Now())
	status := "metadata unreachable or request deferred"
	switch {
	case ok && play.LivePerformance:
		status = "fresh matching play · live version"
	case ok:
		status = "fresh matching play · eligible for recording checks"
	case play.Rejection != "":
		status = play.Rejection
	case adapter.status == http.StatusOK:
		status = "metadata reached · no fresh unambiguous matching play"
	case adapter.status != 0:
		status = fmt.Sprintf("metadata publisher returned HTTP %d", adapter.status)
	}
	_, err := fmt.Fprintf(out, "%s · %s\n", scope, status)
	return err
}
