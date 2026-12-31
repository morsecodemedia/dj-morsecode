package main

import (
	"bufio"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type queueOccurrence struct {
	key     string
	ordinal int
}
type queueSnapshotChange struct {
	action   string
	id       queueOccurrence
	position int
	item     source.MediaItem
}

func queueOccurrences(items []source.MediaItem) []queueOccurrence {
	count := make(map[string]int)
	ids := make([]queueOccurrence, 0, len(items))
	for _, item := range items {
		key := progressKey(item)
		count[key]++
		ids = append(ids, queueOccurrence{key, count[key]})
	}
	return ids
}

func selectiveQueueChanges(current, saved []source.MediaItem) []queueSnapshotChange {
	old, next := queueOccurrences(current), queueOccurrences(saved)
	var changes []queueSnapshotChange
	oldRank := make(map[queueOccurrence]int)
	oldItems := make(map[queueOccurrence]source.MediaItem, len(old))
	nextPositions := make(map[queueOccurrence]int)
	for i, id := range next {
		nextPositions[id] = i + 1
	}
	for i, id := range old {
		if nextPositions[id] == 0 {
			changes = append(changes, queueSnapshotChange{"remove", id, i + 1, current[i]})
			continue
		}
		oldRank[id] = len(oldRank) + 1
		oldItems[id] = current[i]
	}
	rank := 0
	for i, id := range next {
		if oldRank[id] == 0 {
			changes = append(changes, queueSnapshotChange{"add", id, i + 1, saved[i]})
			continue
		}
		rank++
		if oldRank[id] != rank {
			changes = append(changes, queueSnapshotChange{"move", id, i + 1, oldItems[id]})
		}
	}
	return changes
}

func applySelectiveQueueChanges(current []source.MediaItem, changes []queueSnapshotChange, selected []int) []source.MediaItem {
	selectedIDs := make(map[queueOccurrence]bool, len(selected))
	var positioned []queueSnapshotChange
	for _, number := range selected {
		change := changes[number-1]
		selectedIDs[change.id] = true
		if change.action != "remove" {
			positioned = append(positioned, change)
		}
	}
	var unchanged []source.MediaItem
	for i, id := range queueOccurrences(current) {
		if !selectedIDs[id] {
			unchanged = append(unchanged, current[i])
		}
	}
	slices.SortFunc(positioned, func(a, b queueSnapshotChange) int { return a.position - b.position })
	size := len(unchanged) + len(positioned)
	result := make([]source.MediaItem, 0, size)
	sourceIndex := 0
	for i, change := range positioned {
		// Reserve room for later selected rows when a target position exceeds
		// the size of the partially restored queue.
		at := min(change.position-1, size-len(positioned)+i)
		for len(result) < at {
			result = append(result, unchanged[sourceIndex])
			sourceIndex++
		}
		result = append(result, change.item)
	}
	return append(result, unchanged[sourceIndex:]...)

}

func selectiveQueueRestore(filename string, in io.Reader, out io.Writer) error {
	dir, err := queuePresetsDir()
	if err != nil {
		return err
	}
	versions, err := listNamedQueueSnapshots(dir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(versions, func(v namedQueueSnapshot) bool { return v.File == filename })
	if i < 0 || len(versions[i].Items) != 1 || versions[i].Items[0].Name != versions[i].QueueName {
		return fmt.Errorf("choose a listed queue snapshot")
	}
	snapshot := versions[i]
	queues, err := readNamedQueues(dir)
	if err != nil {
		return err
	}
	i = slices.IndexFunc(queues, func(q namedQueue) bool { return q.Name == snapshot.QueueName })
	if i < 0 {
		return fmt.Errorf("snapshot queue is unavailable")
	}
	current := queues[i]
	changes := selectiveQueueChanges(current.Items, snapshot.Items[0].Items)
	for i, change := range changes {
		fmt.Fprintf(out, "%d · %s · position %d · %q", i+1, change.action, change.position, change.item.Title)
		if change.item.QueueGroup != "" {
			fmt.Fprintf(out, " · group %q", change.item.QueueGroup)
		}
		fmt.Fprintln(out)
	}
	if len(changes) == 0 {
		_, err := fmt.Fprintln(out, "The queue matches the snapshot.")
		return err
	}
	fmt.Fprintln(out, "Enter change numbers, group:NAME, or press Enter to cancel.")
	scanner := bufio.NewScanner(in)
	if !scanner.Scan() || scanner.Text() == "" {
		return scanner.Err()
	}
	selected, err := queueRevisionSelection(scanner.Text(), changes)
	if err != nil {
		return err
	}
	next := applySelectiveQueueChanges(current.Items, changes, selected)
	if len(next) == 0 || slices.ContainsFunc(next, func(item source.MediaItem) bool { return !item.Valid() }) {
		return fmt.Errorf("selection would create an empty or invalid queue")
	}
	for i, item := range next {
		fmt.Fprintf(out, "%d · %q\n", i+1, item.Title)
	}
	fmt.Fprintln(out, "Type yes to save the reviewed queue.")
	if !scanner.Scan() || scanner.Text() != "yes" {
		return scanner.Err()
	}
	path := filepath.Join(dir, current.filename())
	return withStateLock(path, func() error {
		latest, err := readOptionalJSON[namedQueue](path)
		if err != nil {
			return err
		}
		if latest.Name != current.Name || !slices.Equal(latest.Items, current.Items) {
			return errStateChanged
		}
		if _, err := writeNamedQueueSnapshot(dir, current, time.Now()); err != nil {
			return err
		}
		return saveStateJSON(path, namedQueue{Name: current.Name, Items: next})
	})
}
