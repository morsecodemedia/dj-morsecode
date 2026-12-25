package main

import (
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/controls"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

type homeItem struct {
	Label  string
	Action controls.Action
	Intent radio.Intent
}

var homeItems = []homeItem{
	{
		Label:  "Pick a vibe",
		Action: controls.ActionOpenVibes,
	},
	{
		Label:  "Set a mood",
		Action: controls.ActionOpenMoods,
	},
	{
		Label:  "Choose a genre",
		Action: controls.ActionOpenGenres,
	},
	{
		Label:  "Tune a station",
		Action: controls.ActionOpenStations,
	},
	{
		Label:  "Favorite stations",
		Action: controls.ActionOpenFavoriteStations,
	},
	{
		Label:  "Play something",
		Action: controls.ActionOpenYouTube,
	},
}

func (m model) homeActive() bool {

	return m.NowPlaying == "" &&
		m.CurrentStationID == "" &&
		m.PendingEntryID == 0
}

func (m model) availableHomeItems() []homeItem {
	items := m.HomeLayout.arrange(m.homeActions(), false)
	for i, item := range items {
		if item.Action == controls.ActionResumeRadioInterlude && i > 0 {
			copy(items[1:i+1], items[:i])
			items[0] = item
			break
		}
	}
	return items
}

func (m model) homeActions() []homeItem {
	items := append([]homeItem(nil), homeItems...)
	items = append(items, homeItem{Label: "Live news & talk", Action: controls.ActionOpenSpokenStations}, homeItem{Label: "Station collections", Action: controls.ActionStationCollections})
	if saved := m.SavedDJSetProgress; saved.valid() && !m.DJSet.active() {
		remaining := (saved.length() - saved.Elapsed).Round(time.Second)
		label := fmt.Sprintf("Resume DJ Set · %s · %s left", setStages[saved.Phase], remaining)
		items = append([]homeItem{{Label: label, Action: controls.ActionResumeDJSet}}, items...)
	} else if m.SavedSession.Intent.Active() {
		items = append([]homeItem{{Label: "Resume Last Session", Action: controls.ActionResumeSession}}, items...)
	}
	if m.RadioInterlude.Ready {
		items = append([]homeItem{{Label: "Resume radio", Action: controls.ActionResumeRadioInterlude}}, items...)
	}
	if len(m.pinnedIntents()) > 0 {
		items = append(items, homeItem{Label: "Favorite vibes and moods", Action: controls.ActionOpenPinnedIntents})
	}
	if m.ObservationHistory != nil && m.ObservationHistory.HasSavedTracks() {
		items = append(items, homeItem{Label: "Saved tracks", Action: controls.ActionOpenSavedTracks})
	}
	if m.hasLocalMusic() {
		items = append(items, homeItem{Label: "Local music", Action: controls.ActionOpenLocalMusic})
	}
	items = append(items, homeItem{Label: "DJ Set", Action: controls.ActionDJSet}, homeItem{Label: "Search sources", Action: controls.ActionSearchSources}, homeItem{Label: "Podcasts", Action: controls.ActionOpenPodcasts})
	if m.ObservationHistory != nil {
		items = append(items, homeItem{Label: "Discovery recap", Action: controls.ActionDiscoveryRecap})
	}
	if len(m.unfinishedMedia()) > 0 {
		items = append([]homeItem{{Label: "Continue listening", Action: controls.ActionContinueListening}}, items...)
	}
	if m.hasRemoteLibrary(source.KindJellyfin) {
		items = append(items, homeItem{Label: "Jellyfin", Action: controls.ActionOpenJellyfin})
	}
	if m.hasRemoteLibrary(source.KindNavidrome) {
		items = append(items, homeItem{Label: "Navidrome", Action: controls.ActionOpenNavidrome})
	}
	items = append(items, homeItem{Label: "Music links", Action: controls.ActionOpenMusicLinks}, homeItem{Label: "Saved moments", Action: controls.ActionSavedMoments}, homeItem{Label: "DJ Notes", Action: controls.ActionDJNoteLibrary})
	if len(m.MediaQueue) > 0 || len(m.SkippedMedia) > 0 {
		items = append(items, homeItem{Label: "Media queue", Action: controls.ActionOpenMediaQueue})
	}
	if intent := m.suggestedIntent(time.Now()); intent.Active() {
		items = append(items, homeItem{Label: "Suggested now · " + intent.Name, Action: controls.ActionSuggestedIntent, Intent: intent})
	}
	return items
}

func (m model) homeLabels() []string {
	items := m.availableHomeItems()
	labels := make([]string, 0, len(items))
	for _, item := range items {
		labels = append(labels, item.Label)
	}
	return labels
}
