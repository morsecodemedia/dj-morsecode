package main

import (
	"fmt"
	"io"
	"net/url"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func reportEndpointTrends(station string, out io.Writer, now time.Time) error {
	sink := observation.OpenUserListeningSink()
	if err := sink.Err(); err != nil {
		return err
	}
	trends := sink.EndpointHealthTrends(station, now, []time.Duration{24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour})
	if len(trends) == 0 {
		fmt.Fprintln(out, "No recent endpoint observations for this station.")
	}
	for i, trend := range trends {
		host := ""
		if endpoint, err := url.Parse(trend.Address); err == nil {
			host = endpoint.Hostname()
		}
		fmt.Fprintf(out, "Endpoint %d %s\n", i+1, host)
		for _, window := range trend.Windows {
			fmt.Fprintf(out, "%s · %d starts · %d failures · %d interruptions · %d recovery starts",
				window.Until.Sub(window.Since), window.Started, window.Failed, window.Dropouts, window.Recovered)
			if window.Timed > 0 {
				fmt.Fprintf(out, " · mean startup %s", window.MeanStartup.Round(time.Millisecond))
			}
			fmt.Fprintln(out)
		}
	}
	return nil
}
