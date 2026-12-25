package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

const musicLinkLabelLimit = 120

var (
	errMusicLink        = errors.New("Paste an HTTPS Spotify or YouTube Music track, album, or playlist link.")
	spotifyItemID       = regexp.MustCompile(`^[A-Za-z0-9]{22}$`)
	spotifyLocale       = regexp.MustCompile(`^intl-[a-z]{2}(?:-[a-z]{2})?$`)
	youTubeVideoID      = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	youTubeCollectionID = regexp.MustCompile(`^[A-Za-z0-9_-]{2,128}$`)
)

type musicLink struct {
	URL        string `json:"url"`
	Label      string `json:"label,omitempty"`
	PlaylistID string `json:"playlist_id,omitempty"`

	provider, kind, id string
}

func parseMusicLink(raw string) (musicLink, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return musicLink{}, errMusicLink
	}
	parts := strings.Split(strings.TrimSuffix(u.Path, "/"), "/")
	switch strings.ToLower(u.Host) {
	case "open.spotify.com":
		if len(parts) == 4 && spotifyLocale.MatchString(parts[1]) {
			parts = parts[1:]
		}
		if len(parts) != 3 || !spotifyItemID.MatchString(parts[2]) {
			break
		}
		kind, id := parts[1], parts[2]
		if kind == "track" || kind == "album" || kind == "playlist" {
			return musicLink{URL: "https://open.spotify.com/" + kind + "/" + id, provider: "Spotify", kind: kind, id: id}, nil
		}
	case "music.youtube.com", "www.youtube.com", "youtube.com":
		query, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			break
		}
		if !strings.EqualFold(u.Host, "music.youtube.com") && u.Path != "/playlist" &&
			(u.Path != "/watch" || !youTubeCollectionID.MatchString(query.Get("list"))) {
			break
		}
		switch u.Path {
		case "/watch":
			if id := query.Get("v"); len(query["v"]) == 1 && youTubeVideoID.MatchString(id) {
				playlist := ""
				if list := query.Get("list"); len(query["list"]) == 1 && youTubeCollectionID.MatchString(list) {
					playlist = list
				}
				return musicLink{URL: "https://music.youtube.com/watch?v=" + id, PlaylistID: playlist, provider: "YouTube Music", kind: "track", id: id}, nil
			}
		case "/playlist":
			if id := query.Get("list"); len(query["list"]) == 1 && youTubeCollectionID.MatchString(id) {
				kind := "playlist"
				if strings.HasPrefix(id, "OLAK5uy_") {
					kind = "album"
				}
				return musicLink{URL: "https://music.youtube.com/playlist?list=" + id, provider: "YouTube Music", kind: kind, id: id}, nil
			}
		default:
			if len(parts) == 3 && parts[1] == "browse" && strings.HasPrefix(parts[2], "MPREb_") && youTubeCollectionID.MatchString(parts[2]) {
				id := parts[2]
				return musicLink{URL: "https://music.youtube.com/browse/" + id, provider: "YouTube Music", kind: "album", id: id}, nil
			}
		}
	}
	return musicLink{}, errMusicLink
}

func (link musicLink) filename() string {
	provider := "spotify"
	if link.provider == "YouTube Music" {
		provider = "youtube-music"
	}
	return fmt.Sprintf("%s-%s-%x.json", provider, link.kind, sha256.Sum256([]byte(link.id)))
}

func (link musicLink) display() string {
	if link.Label == "" {
		return link.provider + " · " + link.kind + " · " + link.id
	}
	return link.Label + " · " + link.provider + " " + link.kind
}

func readMusicLinks(dir string) ([]musicLink, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var links []musicLink
	for _, entry := range entries {
		if !entry.Type().IsRegular() || strings.HasPrefix(entry.Name(), ".") || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() > 4096 {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var saved musicLink
		if json.Unmarshal(data, &saved) != nil {
			continue
		}
		link, err := parseMusicLink(saved.URL)
		if err == nil && link.filename() == entry.Name() && utf8.RuneCountInString(saved.Label) <= musicLinkLabelLimit {
			link.Label = saved.Label
			if link.provider == "YouTube Music" && link.kind == "track" && youTubeCollectionID.MatchString(saved.PlaylistID) {
				link.PlaylistID = saved.PlaylistID
			}
			links = append(links, link)
		}
	}
	slices.SortFunc(links, func(a, b musicLink) int {
		if order := cmp.Compare(strings.ToLower(a.display()), strings.ToLower(b.display())); order != 0 {
			return order
		}
		return cmp.Compare(a.URL, b.URL)
	})
	return links, nil
}

type musicLinksView struct {
	Groups                 musicLinkGroupView
	Batch                  musicLinkBatch
	Open, ContextSearch    bool
	Index                  int
	Provider, Kind         int
	BrowserProvider        int
	Query                  string
	Dir                    string
	Editing, Input, Status string
	Draft                  musicLink
	Links                  []musicLink
}

func (m model) openMusicLinks() model {
	m = m.leaveCommandMode()
	m.MusicLinks = musicLinksView{Open: true}
	dir, err := musicLinksDir()
	if err != nil {
		m.MusicLinks.Status = fmt.Sprintf("Find music link folder: %v", err)
		return m
	}
	m.MusicLinks.Dir = dir
	m.MusicLinks.refresh()
	return m
}

func musicLinksDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "dj-morsecode", "music-links"), nil
}

func planMusicLinkImport(dir string, incoming []musicLink) ([]musicLink, int, error) {
	existing, err := readMusicLinks(dir)
	if err != nil {
		return nil, 0, err
	}
	seen := make(map[string]bool, len(existing))
	for _, link := range existing {
		seen[link.URL] = true
	}
	var additions []musicLink
	skipped := 0
	for _, candidate := range incoming {
		link, err := parseMusicLink(candidate.URL)
		if err != nil || utf8.RuneCountInString(candidate.Label) > musicLinkLabelLimit {
			skipped++
			continue
		}
		if !seen[link.URL] {
			link.Label = strings.TrimSpace(ui.PlainLine(candidate.Label))
			additions = append(additions, link)
			seen[link.URL] = true
		}
	}
	return additions, skipped, nil
}

var musicLinkProviders = []string{"All providers", "Spotify", "YouTube Music"}
var musicLinkKinds = []string{"All types", "track", "album", "playlist"}

func (v musicLinksView) filtered() []musicLink {
	if v.Provider == 0 && v.Kind == 0 && v.Query == "" {
		return v.Links
	}
	var links []musicLink
	for _, link := range v.Links {
		if (v.Provider == 0 || link.provider == musicLinkProviders[v.Provider]) &&
			(v.Kind == 0 || link.kind == musicLinkKinds[v.Kind]) &&
			matchesDiscovery(v.Query, link.Label, link.provider, link.kind, link.id) {
			links = append(links, link)
		}
	}
	return links
}

func (m model) openTrackBrowserSearch(artist, title string) model {
	if strings.TrimSpace(artist+title) == "" {
		return m.leaveCommandMode()
	}
	m = m.leaveCommandMode()
	m.MusicLinks = musicLinksView{Open: true, ContextSearch: true, Editing: "browser", Input: cleanStationName(artist + " " + title)}
	return m
}

func musicBrowserSearchURL(provider int, query string) string {
	if provider == 1 {
		return "https://music.youtube.com/search?" + url.Values{"q": {query}}.Encode()
	}
	return "https://open.spotify.com/search/" + url.PathEscape(query)
}

func (v *musicLinksView) refresh() {
	links, err := readMusicLinks(v.Dir)
	if err != nil {
		v.Status = fmt.Sprintf("Read music links: %v", err)
		return
	}
	v.Links = links
	v.Index = min(v.Index, max(0, len(v.filtered())-1))
}

type musicLinkOpenedMsg struct {
	err           error
	ContextSearch bool
}

func openMusicLinkInBrowser(address string) tea.Msg {
	link, err := parseMusicLink(address)
	if err != nil {
		return musicLinkOpenedMsg{err: err}
	}
	return musicLinkOpenedMsg{err: openInBrowser(link.URL)}
}

func openInBrowser(address string) error {
	program := "xdg-open"
	if runtime.GOOS == "darwin" {
		program = "open"
	}
	return exec.Command(program, address).Run()
}

func (m model) updateMusicLinks(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := &m.MusicLinks
	if v.Groups.Mode != "" {
		return m.updateMusicLinkGroups(key)
	}
	if v.Batch.Open {
		return m.updateMusicLinkBatch(key), nil
	}
	if v.Editing != "" {
		switch key.String() {
		case "tab":
			if v.Editing == "browser" {
				v.BrowserProvider = 1 - v.BrowserProvider
			}
		case "esc":
			if v.ContextSearch {
				v.Open = false
			}
			v.Editing, v.Input, v.Status = "", "", ""
		case "enter":
			switch v.Editing {
			case "filter":
				v.Query, v.Editing, v.Index = strings.TrimSpace(v.Input), "", 0
				return m, nil
			case "browser":
				query := cleanStationName(v.Input)
				if query == "" || utf8.RuneCountInString(query) > 250 {
					v.Status = "Use a search query between 1 and 250 characters."
					return m, nil
				}
				address := musicBrowserSearchURL(v.BrowserProvider, query)
				contextSearch := v.ContextSearch
				if contextSearch {
					v.Open = false
				}
				v.Editing, v.Input, v.Status = "", "", ""
				return m, func() tea.Msg { return musicLinkOpenedMsg{err: openInBrowser(address), ContextSearch: contextSearch} }
			}
			if v.Editing == "url" {
				link, err := parseMusicLink(v.Input)
				if err != nil {
					v.Status = err.Error()
					break
				}
				v.Draft = link
				v.Editing, v.Input, v.Status = "label", "", ""
				break
			}
			label := cleanStationName(v.Input)
			if utf8.RuneCountInString(label) > musicLinkLabelLimit {
				v.Status = "Labels can be up to 120 characters."
				break
			}
			link := v.Draft
			link.Label = label
			path := filepath.Join(v.Dir, link.filename())
			if err := saveStateJSON(path, link); err != nil {
				v.Status = fmt.Sprintf("Save music link: %v", err)
				break
			}
			v.Editing, v.Input, v.Status = "", "", "Link saved."
			v.refresh()
			if index := slices.IndexFunc(v.filtered(), func(saved musicLink) bool { return saved.URL == link.URL }); index >= 0 {
				v.Index = index
			}
		default:
			v.Input = editLine(v.Input, key)
		}
		return m, nil
	}

	links := v.filtered()
	switch key.String() {
	case "p", "P":
		if len(links) == 0 {
			return m, nil
		}
		link := links[v.Index]
		playlist := link.PlaylistID
		if link.provider == "YouTube Music" && link.kind == "playlist" {
			playlist = link.id
		}
		if !youTubeCollectionID.MatchString(playlist) {
			v.Status = "This link has no attached YouTube Music playlist."
			return m, nil
		}
		address := "https://music.youtube.com/playlist?list=" + playlist
		if key.String() == "p" {
			return m, func() tea.Msg { return openMusicLinkInBrowser(address) }
		}
		item, _ := parseMusicLink(address)
		if err := writeStateJSON(filepath.Join(v.Dir, item.filename()), item, false); err != nil && !os.IsExist(err) {
			v.Status = err.Error()
		} else {
			v.Status = "Playlist saved separately."
			v.refresh()
		}

	case "esc":
		v.Open = false
	case "/":
		v.Editing, v.Input, v.Status = "filter", v.Query, ""
	case "tab":
		v.Provider, v.Index = (v.Provider+1)%len(musicLinkProviders), 0
	case "f":
		v.Kind, v.Index = (v.Kind+1)%len(musicLinkKinds), 0
	case "g":
		if v.Dir != "" {
			return m.openMusicLinkGroups(), nil
		}
	case "b":
		if v.Dir != "" {
			v.Batch = musicLinkBatch{Open: true}
		}
	case "w":
		v.Editing, v.Input, v.Status = "browser", "", ""
	case "r":
		if v.Dir != "" && len(links) > 0 {
			v.Draft = links[v.Index]
			v.Editing, v.Input, v.Status = "label", v.Draft.Label, ""
		}
	case "a":
		if v.Dir != "" {
			v.Editing, v.Input, v.Status = "url", "", ""
		}
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(links)-1))
	case "d":
		if len(links) > 0 {
			if err := os.Remove(filepath.Join(v.Dir, links[v.Index].filename())); err != nil && !errors.Is(err, os.ErrNotExist) {
				v.Status = fmt.Sprintf("Remove music link: %v", err)
				break
			}
			v.Status = "Link removed."
			v.refresh()
		}
	case "enter":
		if len(links) > 0 {
			address := links[v.Index].URL
			return m, func() tea.Msg { return openMusicLinkInBrowser(address) }
		}
	}
	return m, nil
}

func (m model) renderMusicLinks() string {
	v := m.MusicLinks
	if v.Groups.Mode != "" {
		return m.renderMusicLinkGroups()
	}
	if v.Batch.Open {
		return m.renderMusicLinkBatch()
	}
	var rows []string
	var footer string
	if v.Editing != "" {
		prompt := "Paste a Spotify or YouTube Music link"
		footer = "enter continue • esc cancel"
		switch v.Editing {
		case "label":
			prompt, footer = "Name this link (optional)", "enter save • esc cancel"
		case "filter":
			prompt, footer = "Search saved links", "enter filter • esc cancel"
		case "browser":
			prompt = "Search " + musicLinkProviders[v.BrowserProvider+1] + " in browser"
			footer = "tab provider • enter open search • esc cancel"
		}
		rows = append(rows, prompt, v.Input+"▏")
	} else {
		links := v.filtered()
		footer = "/ filter • tab provider • f type • w web search • a add • b import • g collections • esc back"
		header := musicLinkProviders[v.Provider] + " · " + musicLinkKinds[v.Kind]
		if v.Query != "" {
			header += " · " + v.Query
		}
		rows = append(rows, header)
		if len(links) == 0 {
			rows = append(rows, "No matching saved links.")
		} else {
			footer = "enter open in browser • r rename • d remove • " + footer
			reserved := 2
			if v.Status != "" {
				reserved++
			}
			count := m.visibleListRows(footer, reserved)
			start := min(max(0, v.Index-count/2), max(0, len(links)-count))
			for index, link := range links[start:min(start+count, len(links))] {
				label := link.display()
				if index+start == v.Index {
					label = "▶ " + label
				}
				rows = append(rows, label)
			}
			rows = append(rows, links[v.Index].URL)
			if links[v.Index].provider == "YouTube Music" && (links[v.Index].PlaylistID != "" || links[v.Index].kind == "playlist") {
				footer = "p open playlist • P save playlist • " + footer
			}
		}
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderWrappedControls("MUSIC LINKS", rows, m.Width, footer)
}
