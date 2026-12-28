package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type namedQueueSnapshot struct {
	QueueName string       `json:"queueName"`
	CreatedAt time.Time    `json:"createdAt"`
	Items     []namedQueue `json:"items"`
	File      string       `json:"-"`
}

// listNamedQueueSnapshots is read-only and returns valid snapshots newest first.
func listNamedQueueSnapshots(dir string) ([]namedQueueSnapshot, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []namedQueueSnapshot
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasPrefix(entry.Name(), "snapshot-") || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var snapshot namedQueueSnapshot
		if json.Unmarshal(data, &snapshot) == nil && validQueueName(snapshot.QueueName) && len(snapshot.Items) > 0 {
			snapshot.File = entry.Name()
			result = append(result, snapshot)
		}
	}
	slices.SortFunc(result, func(a, b namedQueueSnapshot) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return result, nil
}

// snapshotNamedQueue captures an existing queue under its normal state lock.
func snapshotNamedQueue(dir, name string, reviewed namedQueue, now time.Time) (string, error) {
	if !validQueueName(name) || reviewed.Name != name || len(reviewed.Items) == 0 {
		return "", fmt.Errorf("invalid reviewed queue")
	}
	path := filepath.Join(dir, reviewed.filename())
	var snapshotPath string
	err := withStateLock(path, func() error {
		queues, err := readNamedQueues(dir)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(queues, func(q namedQueue) bool { return q.Name == reviewed.Name && slices.Equal(q.Items, reviewed.Items) }) {
			return fmt.Errorf("the saved queue changed; reopen it to review")
		}
		snapshotPath, err = writeNamedQueueSnapshot(dir, reviewed, now)
		return err
	})
	return snapshotPath, err
}

func writeNamedQueueSnapshot(dir string, reviewed namedQueue, now time.Time) (string, error) {
	snapshot := namedQueueSnapshot{QueueName: reviewed.Name, CreatedAt: now.UTC(), Items: []namedQueue{reviewed}}
	path := filepath.Join(dir, fmt.Sprintf("snapshot-%s-%s.json", reviewed.filename()[:12], now.UTC().Format("20060102T150405.000000000Z")))
	return path, writeStateJSON(path, snapshot, false)
}

// restoreNamedQueueSnapshot replaces a queue only when the caller's reviewed current value still matches.
func restoreNamedQueueSnapshot(dir, snapshotPath string, reviewedCurrent namedQueue) error {
	data, err := os.ReadFile(snapshotPath)
	if err != nil {
		return err
	}
	var snapshot namedQueueSnapshot
	if json.Unmarshal(data, &snapshot) != nil || !validQueueName(snapshot.QueueName) || len(snapshot.Items) != 1 || snapshot.Items[0].Name != snapshot.QueueName || snapshot.QueueName != reviewedCurrent.Name || len(snapshot.Items[0].Items) == 0 {
		return fmt.Errorf("invalid queue snapshot")
	}
	path := filepath.Join(dir, reviewedCurrent.filename())
	return withStateLock(path, func() error {
		queues, err := readNamedQueues(dir)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(queues, func(q namedQueue) bool {
			return q.Name == reviewedCurrent.Name && slices.Equal(q.Items, reviewedCurrent.Items)
		}) {
			return fmt.Errorf("the saved queue changed; reopen it to review")
		}
		if _, err := writeNamedQueueSnapshot(dir, reviewedCurrent, time.Now()); err != nil {
			return err
		}
		return saveStateJSON(path, snapshot.Items[0])
	})
}

func manageNamedQueueSnapshots(args []string, in io.Reader, out io.Writer) error {
	dir, err := queuePresetsDir()
	if err != nil {
		return err
	}
	snapshots, err := listNamedQueueSnapshots(dir)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		for _, snapshot := range snapshots {
			fmt.Fprintf(out, "%s · %q · %s\n", snapshot.File, snapshot.QueueName, snapshot.CreatedAt.Format(time.RFC3339))
		}
		return nil
	}
	if len(args) != 1 {
		return fmt.Errorf("use dj queue-snapshots [SNAPSHOT]")
	}
	i := slices.IndexFunc(snapshots, func(snapshot namedQueueSnapshot) bool { return snapshot.File == args[0] })
	if i < 0 {
		return fmt.Errorf("choose a listed queue snapshot")
	}
	snapshot := snapshots[i]
	if len(snapshot.Items) != 1 {
		return fmt.Errorf("invalid queue snapshot")
	}
	queues, err := readNamedQueues(dir)
	if err != nil {
		return err
	}
	current := slices.IndexFunc(queues, func(q namedQueue) bool { return q.Name == snapshot.QueueName })
	if current < 0 {
		return fmt.Errorf("the snapshot's original queue does not exist")
	}
	fmt.Fprintf(out, "Restore %q from %s (%d current items → %d saved items)\n", snapshot.QueueName, snapshot.CreatedAt.Format(time.RFC3339), len(queues[current].Items), len(snapshot.Items[0].Items))
	approved, err := confirmTransfer(in, out)
	if err != nil || !approved {
		return err
	}
	return restoreNamedQueueSnapshot(dir, filepath.Join(dir, snapshot.File), queues[current])
}
