package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

func playlistLocalItem(m model, path string) source.MediaItem {
	path, err := filepath.Abs(path)
	if err != nil {
		return source.MediaItem{}
	}
	for _, catalog := range m.localCatalogs() {
		root, err := filepath.Abs(catalog.Directory)
		if err != nil {
			continue
		}
		root, err = filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(relative) {
			continue
		}
		kind := source.MediaTrack
		if strings.EqualFold(filepath.Ext(path), ".m4b") {
			kind = source.MediaAudiobook
		}
		item := source.MediaItem{Kind: kind, Ref: source.ItemRef{ID: filepath.ToSlash(relative), URI: path, Name: filepath.Base(path),
			Source: source.Source{Kind: source.KindLocal, ID: catalog.ID, URI: root}}}
		if _, err := catalog.PlaybackPath(item); err == nil {
			return item
		}
	}
	return source.MediaItem{}
}

func importQueuePlaylist(path, name string, in io.Reader, out io.Writer) error {
	return reviewQueuePlaylist(path, name, in, out, nil)
}

func reviewQueuePlaylist(path, name string, in io.Reader, out io.Writer, replacements map[string]string) error {
	name = strings.TrimSpace(name)
	if !validQueueName(name) {
		return fmt.Errorf("choose a valid queue name")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("choose a regular playlist file")
	}
	data, err := remote.ReadLimit(f, 4<<20)
	if err != nil {
		return err
	}
	roots, err := configuredLocalLibraries()
	if err != nil {
		return err
	}
	m := model{MusicDirectory: configuredMusicDirectory(), MusicRoots: roots}
	q := namedQueue{Name: name}
	scanner := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	seen := make(map[string]bool)
	for scanner.Scan() {
		row := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(row, "#EXT-X-") {
			return fmt.Errorf("an HLS manifest cannot be imported as a queue")
		}
		if row == "" || strings.HasPrefix(row, "#") {
			continue
		}
		if parsed, err := url.Parse(row); err == nil && parsed.IsAbs() {
			fmt.Fprintln(out, "Skip unsupported remote entry")
			continue
		}
		local := row
		if !filepath.IsAbs(local) {
			local = filepath.Join(filepath.Dir(path), filepath.FromSlash(local))
		}
		item := playlistLocalItem(m, local)
		if !item.Valid() {
			if mapped := replacements[row]; mapped != "" {
				mappedPath := mapped
				if !filepath.IsAbs(mappedPath) {
					mappedPath = filepath.Join(filepath.Dir(path), filepath.FromSlash(mappedPath))
				}
				item = playlistLocalItem(m, mappedPath)
				if item.Valid() {
					fmt.Fprintf(out, "Substitute %q → %q\n", filepath.Base(local), item.Ref.Name)
				}
			}
			if !item.Valid() {
				fmt.Fprintln(out, "Skip missing or unsupported file "+ui.PlainLine(filepath.Base(local)))
				continue
			}
		}
		key := progressKey(item)
		if seen[key] {
			fmt.Fprintln(out, "Repeated entry "+ui.PlainLine(item.Ref.Name))
		}
		seen[key] = true
		fmt.Fprintln(out, "Add "+ui.PlainLine(item.Ref.Name))
		q.Items = append(q.Items, item)
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if len(q.Items) == 0 {
		return fmt.Errorf("no playable local items to import")
	}
	if in == nil {
		_, err = fmt.Fprintf(out, "%d playable queue entries after review.\n", len(q.Items))
		return err
	}
	fmt.Fprintf(out, "Save %d items as %q?\n", len(q.Items), q.Name)
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	dir, err := queuePresetsDir()
	if err != nil {
		return err
	}
	return writeStateJSON(filepath.Join(dir, q.filename()), q, false)
}

func exportQueuePlaylist(name, path string, out io.Writer) error {
	dir, err := queuePresetsDir()
	if err != nil {
		return err
	}
	queues, err := readNamedQueues(dir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(queues, func(q namedQueue) bool { return strings.EqualFold(q.Name, strings.TrimSpace(name)) })
	if i < 0 {
		return fmt.Errorf("named queue %q was not found", name)
	}
	return exportLocalPlaylist(queues[i].Items, path, out)
}

func exportLocalPlaylist(items []source.MediaItem, path string, out io.Writer) error {

	roots, err := configuredLocalLibraries()
	if err != nil {
		return err
	}
	m := model{MusicDirectory: configuredMusicDirectory(), MusicRoots: roots}
	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return err
	}
	var data strings.Builder
	data.WriteString("#EXTM3U\n")
	count := 0
	for _, item := range items {
		if item.Ref.Source.Kind != source.KindLocal {
			continue
		}
		local, err := m.localPlaybackPath(item)
		if err != nil || strings.ContainsAny(local, "\r\n") {
			continue
		}
		relative, err := filepath.Rel(base, local)
		if err != nil {
			continue
		}
		fmt.Fprintf(&data, "./%s\n", filepath.ToSlash(relative))
		count++
	}
	if count == 0 {
		return fmt.Errorf("no available local entries to export")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = file.WriteString(data.String())
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return err
	}
	_, err = fmt.Fprintf(out, "Exported %d tracks, skipped %d unavailable or unsupported entries.\n", count, len(items)-count)
	return err
}

func queueImportPreflight(args []string, in io.Reader, out io.Writer) error {
	if len(args) < 2 || len(args) > 4 {
		return fmt.Errorf("use dj queue-import-review FILE NAME [SUBSTITUTIONS.json] [--apply]")
	}
	var apply io.Reader
	if args[len(args)-1] == "--apply" {
		apply = in
		args = args[:len(args)-1]
	}
	if len(args) != 2 && len(args) != 3 {
		return fmt.Errorf("provide a playlist and queue name")
	}
	var mapping map[string]string
	if len(args) == 3 {
		var err error
		mapping, err = readOfflineAuditFile[map[string]string](args[2], 256<<10)
		if err != nil {
			return err
		}
	}
	return reviewQueuePlaylist(args[0], args[1], apply, out, mapping)
}
