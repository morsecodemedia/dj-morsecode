package main

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

type stagedOfflinePack struct {
	Name   string
	Paused bool
	Pack   approvedOfflinePack
}

func addStagedOfflinePack(name string, pack approvedOfflinePack) error {
	pack.Name = name
	if !validQueueName(name) {
		return fmt.Errorf("choose a valid pack name")
	}
	path, err := appConfigPath("staged-offline-packs.json")
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		packs, err := readOptionalJSON[[]stagedOfflinePack](path)
		if err != nil {
			return err
		}
		if len(packs) >= 30 || slices.ContainsFunc(packs, func(p stagedOfflinePack) bool { return strings.EqualFold(p.Name, name) }) {
			return fmt.Errorf("choose a unique name; up to 30 packs can be staged")
		}
		return saveStateJSON(path, append(packs, stagedOfflinePack{Name: name, Pack: pack}))
	})
}

func manageStagedOfflinePacks(args []string, in io.Reader, out io.Writer, now time.Time) error {
	path, err := appConfigPath("staged-offline-packs.json")
	if err != nil {
		return err
	}
	if len(args) == 0 {
		packs, err := readOptionalJSON[[]stagedOfflinePack](path)
		if err != nil {
			return err
		}
		seen := make(map[string]bool)
		var bytes int64
		for i, p := range packs {
			fmt.Fprintf(out, "%d · %q · %d episodes · paused %t\n", i+1, p.Name, len(p.Pack.Episodes), p.Paused)
			for _, item := range p.Pack.Episodes {
				key := progressKey(item)
				if seen[key] {
					fmt.Fprintf(out, "  Shared episode · %q\n", item.Title)
					continue
				}
				seen[key] = true
				if _, size := localPodcastEpisode(item); size == 0 {
					bytes += item.EnclosureBytes
				}
			}
		}
		_, err = fmt.Fprintf(out, "%d estimated unique pending bytes\n", bytes)
		return err
	}
	if len(args) == 1 && args[0] == "run-next" {
		return runFirstOfflinePack(in, out, now)
	}
	if len(args) < 2 || len(args) > 3 {
		return fmt.Errorf("use dj offline-packs [pause|resume|run NAME | move NAME POSITION]")
	}
	return withStateLock(path, func() error {
		packs, err := readOptionalJSON[[]stagedOfflinePack](path)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(packs, func(p stagedOfflinePack) bool { return strings.EqualFold(p.Name, args[1]) })
		if i < 0 {
			return fmt.Errorf("pack is unavailable")
		}
		switch args[0] {
		case "preview":
			return previewOfflinePackSpace(packs[i].Pack, out)
		case "pause", "resume":
			if len(args) != 2 {
				return fmt.Errorf("provide a pack name")
			}
			packs[i].Paused = args[0] == "pause"
		case "move":
			if len(args) != 3 {
				return fmt.Errorf("provide a pack position")
			}
			position, err := strconv.Atoi(args[2])
			if err != nil || position < 1 || position > len(packs) {
				return fmt.Errorf("invalid pack position")
			}
			pack := packs[i]
			packs = slices.Delete(packs, i, i+1)
			packs = slices.Insert(packs, position-1, pack)
		case "run":
			if len(args) != 2 || packs[i].Paused {
				return fmt.Errorf("resume the pack before scheduling")
			}
			shared, err := appConfigPath("approved-offline-pack.json")
			if err != nil {
				return err
			}
			return withStateLock(shared, func() error {
				current, err := readOptionalJSON[approvedOfflinePack](shared)
				if err != nil {
					return err
				}
				if len(current.Episodes) > 0 {
					return fmt.Errorf("finish the currently approved pack before running another")
				}
				if err := saveStateJSON(shared, packs[i].Pack); err != nil {
					return err
				}
				if err := saveStateJSON(path, slices.Delete(packs, i, i+1)); err != nil {
					return err
				}
				return scheduleApprovedOfflinePack(shared, packs[i].Pack, out, now)
			})
		default:
			return fmt.Errorf("choose pause, resume, run, or move")
		}
		return saveStateJSON(path, packs)
	})
}
