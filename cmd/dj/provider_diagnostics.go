package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/podcast"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

type providerReport struct {
	Request uint64
	Rows    []string
}

type providerDiagnostics struct {
	Open    bool
	Request uint64
	Rows    []string
	Cancel  context.CancelFunc
}

func diagnosticProviderStatus(err error) string {
	if err == nil {
		return "reachable · catalog responded"
	}
	var netErr net.Error
	var syntax *json.SyntaxError
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "401"), strings.Contains(text, "403"), strings.Contains(text, "api key"), strings.Contains(text, "unauthorized"):
		return "authentication rejected"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr), strings.Contains(text, "could not reach"):
		return "unreachable or timed out"
	case errors.As(err, &syntax), strings.Contains(text, "invalid"), strings.Contains(text, "parse"):
		return "invalid catalog response"
	default:
		return "catalog request failed"
	}
}

func diagnosticProviderCooldown(scope string, now time.Time) string {
	remaining := remote.ProviderCooldownRemaining(scope, now)
	if remaining <= 0 {
		return ""
	}
	return " · cooldown " + ((remaining + time.Second - 1) / time.Second * time.Second).String() + " remaining"
}

func (m model) checkProviders() (tea.Model, tea.Cmd) {
	m = m.notePlaybackIncident(time.Now(), incidentProviderStart, time.Time{})
	m = m.leaveCommandMode()
	if m.ProviderDiagnostics.Cancel != nil {
		m.ProviderDiagnostics.Cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	request := m.ProviderDiagnostics.Request + 1
	m.ProviderDiagnostics = providerDiagnostics{Open: true, Request: request, Cancel: cancel}
	type check struct {
		name, scope string
		run         func(context.Context) error
	}
	configErrors := m.ProviderConfigErrors
	checks := []check{{name: "Local music"}, {name: "Navidrome", scope: "navidrome"}, {name: "Jellyfin", scope: "jellyfin"}, {name: "Apple Music", scope: "applemusic"}, {name: "Podcast RSS"}}
	if m.hasLocalMusic() {
		checks[0].run = func(context.Context) error {
			for _, catalog := range m.localCatalogs() {
				info, err := os.Stat(catalog.Directory)
				if err != nil || !info.IsDir() {
					return errors.New("could not reach a configured local folder")
				}
				folder, err := os.Open(catalog.Directory)
				if err != nil {
					return errors.New("could not reach a configured local folder")
				}
				if err := folder.Close(); err != nil {
					return err
				}
			}
			return nil
		}
	}

	for i := 1; i <= 3; i++ {
		if !slices.Contains(m.discoveryProviderNames(), checks[i].name) {
			continue
		}
		search := m.discoverySourceSearch(checks[i].name, "diagnostic")
		checks[i].run = func(ctx context.Context) error { _, err := search(ctx); return err }
	}
	if len(m.PodcastSubscriptions) > 0 {
		sub := m.PodcastSubscriptions[0]
		checks[4].run = func(ctx context.Context) error {
			_, err := refreshSubscribedPodcast(ctx, sub, podcast.Feed{})
			return err
		}
	}
	return m, func() tea.Msg {
		results := make(chan string, len(checks))
		for _, check := range checks {
			go func() {
				status := "not configured"
				if configErrors[check.name] {
					status = "configuration invalid"
				} else if check.run != nil {
					status = diagnosticProviderStatus(check.run(ctx))
				}
				results <- fmt.Sprintf("%s · %s%s", check.name, status, diagnosticProviderCooldown(check.scope, time.Now()))
			}()
		}
		var rows []string
		for range checks {
			rows = append(rows, <-results)
		}
		for _, scope := range []string{"musicbrainz", "lastfm", "lrclib"} {
			if cooldown := diagnosticProviderCooldown(scope, time.Now()); cooldown != "" {
				rows = append(rows, scope+cooldown)
			}
		}
		slices.Sort(rows)
		return providerReport{Request: request, Rows: rows}
	}
}

func (m model) receiveProviderReport(report providerReport) model {
	v := &m.ProviderDiagnostics
	if v.Open && v.Request == report.Request && v.Cancel != nil {
		v.Cancel()
		v.Cancel = nil
		v.Rows = report.Rows
		m = m.notePlaybackIncident(time.Now(), incidentProviderFinish, time.Time{})
	}
	return m
}

func (m model) updateProviderDiagnostics(key string) (tea.Model, tea.Cmd) {
	v := &m.ProviderDiagnostics
	switch key {
	case "esc":
		if v.Cancel != nil {
			v.Cancel()
			v.Cancel = nil
		}
		v.Open = false
	case "r":
		return m.checkProviders()
	}
	return m, nil
}

func (m model) renderProviderDiagnostics() string {
	rows := m.ProviderDiagnostics.Rows
	if m.ProviderDiagnostics.Cancel != nil {
		rows = []string{"Checking provider connections…"}
	}
	return ui.RenderWrappedControls("PROVIDER CONNECTIONS", rows, m.Width, "r retry • esc back")
}
