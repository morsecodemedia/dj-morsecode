package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

func musicHandoffCLI(args []string, in io.Reader, out io.Writer) error {
	dir, err := musicLinksDir()
	if err != nil {
		return err
	}
	links, err := readMusicLinks(dir)
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "group" {
		return musicHandoffGroup(dir, links, args[1:], in, out)
	}
	if len(args) == 0 {
		for _, link := range links {
			fmt.Fprintf(out, "%q · %s\n", link.display(), handoffDestination(link))
		}
		return nil
	}
	if len(args) != 2 {
		return fmt.Errorf("use music-handoff [preview|save|open URL | import FILE]")
	}
	if args[0] == "import" {
		data, err := readMusicLinkBatchFile(args[1])
		if err != nil {
			return err
		}
		rows := reviewMusicLinkBatch(strings.TrimPrefix(data, "\ufeff"), links)
		for _, row := range rows {
			fmt.Fprintln(out, row.Label)
		}
		ok, err := confirmTransfer(in, out)
		if err != nil || !ok {
			return err
		}
		for _, row := range rows {
			if row.Selected {
				err := writeStateJSON(filepath.Join(dir, row.Link.filename()), row.Link, false)
				if err != nil && !os.IsExist(err) {
					return err
				}
			}
		}
		return nil
	}
	link, err := parseMusicLink(args[1])
	if err != nil {
		return err
	}
	index := slices.IndexFunc(links, func(saved musicLink) bool { return saved.filename() == link.filename() })
	if index >= 0 {
		prior := links[index]
		link.Label = prior.Label
		fmt.Fprintf(out, "Already saved · %s\n", handoffDestination(prior))
		if link.PlaylistID == "" {
			link.PlaylistID = prior.PlaylistID
		}
	}
	fmt.Fprintln(out, handoffDestination(link))
	switch args[0] {
	case "preview":
		return nil
	case "open":
		ok, err := confirmTransfer(in, out)
		if err != nil || !ok {
			return err
		}
		return openInBrowser(handoffDestination(link))
	case "save":
		if index >= 0 && links[index].PlaylistID == link.PlaylistID {
			return nil
		}
		ok, err := confirmTransfer(in, out)
		if err != nil || !ok {
			return err
		}
		path := filepath.Join(dir, link.filename())
		return withStateLock(path, func() error {
			latest, err := readOptionalJSON[musicLink](path)
			if err != nil {
				return err
			}
			if index < 0 {
				return writeStateJSON(path, link, false)
			}
			if latest.URL != links[index].URL || latest.PlaylistID != links[index].PlaylistID || latest.Label != links[index].Label {
				return errStateChanged
			}
			return saveStateJSON(path, link)
		})
	default:
		return fmt.Errorf("choose preview, save, open, or import")
	}
}

func handoffDestination(link musicLink) string {
	if link.provider == "YouTube Music" && link.PlaylistID != "" {
		return link.URL + "&list=" + link.PlaylistID
	}
	return link.URL
}

func musicHandoffGroup(dir string, links []musicLink, args []string, in io.Reader, out io.Writer) error {
	path := filepath.Join(dir, "collections.json")
	groups, err := readOptionalJSON[[]musicLinkGroup](path)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		for _, group := range groups {
			fmt.Fprintf(out, "%q · %d links\n", group.Name, len(group.URLs))
		}
		return nil
	}
	if len(args) > 2 || !validQueueName(args[0]) {
		return fmt.Errorf("use music-handoff group [NAME [ORDERED_LINKS.txt]]")
	}
	name := args[0]
	index := slices.IndexFunc(groups, func(group musicLinkGroup) bool { return strings.EqualFold(group.Name, name) })
	saved := make(map[string]musicLink, len(links))
	for _, link := range links {
		saved[link.URL] = link
	}
	if len(args) == 1 {
		if index < 0 {
			return fmt.Errorf("saved handoff collection is unavailable")
		}
		for _, address := range groups[index].URLs {
			if link, ok := saved[address]; ok {
				fmt.Fprintf(out, "%q · %s\n", link.display(), handoffDestination(link))
			} else {
				fmt.Fprintln(out, "Saved link is unavailable.")
			}
		}
		return nil
	}
	input, err := readMusicLinkBatchFile(args[1])
	if err != nil {
		return err
	}
	draft := musicLinkGroup{Name: name}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimPrefix(input, "\ufeff"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		link, err := parseMusicLink(line)
		if err != nil {
			return err
		}
		prior, ok := saved[link.URL]
		if !ok {
			return fmt.Errorf("save or import each link before organizing its collection")
		}
		if seen[link.URL] {
			continue
		}
		if len(draft.URLs) >= 1000 {
			return fmt.Errorf("choose at most 1000 links")
		}
		seen[link.URL] = true
		draft.URLs = append(draft.URLs, link.URL)
		fmt.Fprintf(out, "%d · %q\n", len(draft.URLs), prior.display())
	}
	if len(draft.URLs) == 0 {
		return fmt.Errorf("choose at least one saved link")
	}
	if index >= 0 {
		draft.Name = groups[index].Name
	}
	fmt.Fprintf(out, "Save the reviewed order for %q?\n", draft.Name)
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		latest, err := readOptionalJSON[[]musicLinkGroup](path)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(groups, latest) {
			return errStateChanged
		}
		current, err := readMusicLinks(dir)
		if err != nil {
			return err
		}
		for _, address := range draft.URLs {
			if !slices.ContainsFunc(current, func(link musicLink) bool { return link.URL == address }) {
				return errStateChanged
			}
		}
		if index >= 0 {
			latest[index] = draft
		} else {
			latest = append(latest, draft)
		}
		return saveStateJSON(path, latest)
	})
}
