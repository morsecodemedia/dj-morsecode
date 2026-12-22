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
	URL   string `json:"url"`
	Label string `json:"label,omitempty"`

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
	case "music.youtube.com":
		query, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			break
		}
		switch u.Path {
		case "/watch":
			if id := query.Get("v"); len(query["v"]) == 1 && youTubeVideoID.MatchString(id) {
				return musicLink{URL: "https://music.youtube.com/watch?v=" + id, provider: "YouTube Music", kind: "track", id: id}, nil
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
	Open                   bool
	Index                  int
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

func (v *musicLinksView) refresh() {
	links, err := readMusicLinks(v.Dir)
	if err != nil {
		v.Status = fmt.Sprintf("Read music links: %v", err)
		return
	}
	v.Links = links
	v.Index = min(v.Index, max(0, len(v.Links)-1))
}

type musicLinkOpenedMsg struct {
	err error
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
	if v.Editing != "" {
		switch key.String() {
		case "esc":
			v.Editing, v.Input, v.Status = "", "", ""
		case "enter":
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
			label := strings.TrimSpace(v.Input)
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
			if index := slices.IndexFunc(v.Links, func(saved musicLink) bool { return saved.URL == link.URL }); index >= 0 {
				v.Index = index
			}
		default:
			v.Input = editLine(v.Input, key)
		}
		return m, nil
	}

	switch key.String() {
	case "esc":
		v.Open = false
	case "a":
		if v.Dir != "" {
			v.Editing, v.Input, v.Status = "url", "", ""
		}
	case "up", "k":
		v.Index = max(0, v.Index-1)
	case "down", "j":
		v.Index = min(v.Index+1, max(0, len(v.Links)-1))
	case "d":
		if len(v.Links) > 0 {
			if err := os.Remove(filepath.Join(v.Dir, v.Links[v.Index].filename())); err != nil && !errors.Is(err, os.ErrNotExist) {
				v.Status = fmt.Sprintf("Remove music link: %v", err)
				break
			}
			v.Status = "Link removed."
			v.refresh()
		}
	case "enter":
		if len(v.Links) > 0 {
			address := v.Links[v.Index].URL
			return m, func() tea.Msg { return openMusicLinkInBrowser(address) }
		}
	}
	return m, nil
}

func (m model) renderMusicLinks() string {
	v := m.MusicLinks
	var rows []string
	footer := "a add link • esc back"
	if v.Editing != "" {
		prompt := "Paste a Spotify or YouTube Music link"
		if v.Editing == "label" {
			prompt = "Name this link (optional)"
		}
		rows = append(rows, prompt, v.Input+"▏")
		footer = "enter continue • ctrl+u clear • esc cancel"
		if v.Editing == "label" {
			footer = "enter save • ctrl+u clear • esc cancel"
		}
	} else if len(v.Links) > 0 {
		count := max(1, m.infoListRows()-2)
		start := min(max(0, v.Index-count/2), max(0, len(v.Links)-count))
		for index, link := range v.Links[start:min(start+count, len(v.Links))] {
			label := link.display()
			if index+start == v.Index {
				label = "▶ " + label
			}
			rows = append(rows, label)
		}
		rows = append(rows, v.Links[v.Index].URL)
		footer = "enter open in browser • a add link • d remove • esc back"
	} else {
		rows = append(rows, "Save Spotify and YouTube Music links to open in your browser.")
	}
	if v.Status != "" {
		rows = append(rows, v.Status)
	}
	return ui.RenderInfoList("MUSIC LINKS", rows, m.Width, footer)
}
