package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func queueRevisionHistory(args []string, out io.Writer) error {
	if len(args) != 1 && len(args) != 3 {
		return fmt.Errorf("use queue-revisions NAME [BEFORE AFTER] (use current for the saved queue)")
	}
	dir, err := queuePresetsDir()
	if err != nil {
		return err
	}
	revisions, err := listNamedQueueSnapshots(dir)
	if err != nil {
		return err
	}
	revisions = slices.DeleteFunc(revisions, func(snapshot namedQueueSnapshot) bool {
		return !strings.EqualFold(snapshot.QueueName, args[0]) || len(snapshot.Items) != 1 || snapshot.Items[0].Name != snapshot.QueueName
	})
	if len(args) == 1 {
		for _, entry := range revisions {
			fmt.Fprintf(out, "%s · %s · %d items\n", entry.File, entry.CreatedAt.Local().Format("2006-01-02 15:04:05"), len(entry.Items[0].Items))
		}
		if len(revisions) == 0 {
			fmt.Fprintln(out, "No revisions for this queue.")
		}
		return nil
	}
	items := func(key string) ([]source.MediaItem, error) {
		if key == "current" {
			queues, err := readNamedQueues(dir)
			if err != nil {
				return nil, err
			}
			for _, queue := range queues {
				if strings.EqualFold(queue.Name, args[0]) {
					return queue.Items, nil
				}
			}
		}
		for _, revision := range revisions {
			if revision.File == key {
				return revision.Items[0].Items, nil
			}
		}
		return nil, fmt.Errorf("unknown revision %q for this queue", key)
	}
	before, err := items(args[1])
	if err != nil {
		return err
	}
	after, err := items(args[2])
	if err != nil {
		return err
	}
	return writeQueueSnapshotDiff(out, before, after)
}

func queueRevisionSelection(raw string, changes []queueSnapshotChange) ([]int, error) {
	if !strings.HasPrefix(raw, "group:") {
		return reviewedQueueNumbers(raw, len(changes))
	}
	group := strings.TrimSpace(strings.TrimPrefix(raw, "group:"))
	if group == "" {
		return nil, fmt.Errorf("choose a queue group")
	}
	var selection []int
	for i, change := range changes {
		if change.item.QueueGroup == group {
			selection = append(selection, i+1)
		}
	}
	if len(selection) == 0 {
		return nil, fmt.Errorf("no changed items in that group")
	}
	return selection, nil
}
