package main

import "github.com/morsecodemedia/dj-morsecode/internal/controls"

type homeItem struct {
	Label  string
	Action controls.Action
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
	items := append([]homeItem(nil), homeItems...)
	if m.SavedSession.Intent.Active() {
		items = append([]homeItem{{"Resume Last Session", controls.ActionResumeSession}}, items...)
	}
	if len(m.pinnedIntents()) > 0 {
		items = append(items, homeItem{"Favorite vibes and moods", controls.ActionOpenPinnedIntents})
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
