package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"
)

const broadcastScheduleFile = "broadcast-schedule.json"
const broadcastStartGrace = 30 * time.Second

var broadcastArtifactName = regexp.MustCompile(`^broadcast-audio-[A-Za-z0-9]+$`)

type broadcastAiring struct {
	PublicTitle         string `json:",omitempty"`
	Plan, Title, Status string
	Start, End          time.Time
	Destination         broadcastDestination
	Artifact            string
	Digest              [32]byte
	Recovery            []broadcastRecoverySlot `json:",omitempty"`
}

func broadcastOccurrences(plan broadcastPlan, zone string, weeks int) ([]broadcastAiring, error) {
	duration := plan.End.Sub(plan.Start)
	if duration <= 0 || duration > 4*time.Hour || weeks < 1 || weeks > 52 {
		return nil, fmt.Errorf("choose 1–52 airings of at most four hours")
	}
	if zone == "" {
		return []broadcastAiring{{Title: plan.Title, Start: plan.Start, End: plan.End}}, nil
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "Local" {
		return nil, fmt.Errorf("choose an IANA time zone")
	}
	first := plan.Start.In(loc)
	var airings []broadcastAiring
	for i := range weeks {
		day := first.AddDate(0, 0, 7*i)
		at := time.Date(day.Year(), day.Month(), day.Day(), first.Hour(), first.Minute(), first.Second(), 0, loc)
		if i == 0 {
			at = first
		}
		if at.Hour() == first.Hour() && at.Minute() == first.Minute() {
			airings = append(airings, broadcastAiring{Title: plan.Title, Start: at, End: at.Add(duration)})
		}
	}
	return airings, nil
}

func armBroadcast(ctx context.Context, args []string, in io.Reader, out io.Writer, now time.Time) error {
	if len(args) != 2 && len(args) != 5 {
		return fmt.Errorf("use dj broadcast-arm NAME DESTINATION.json [--weekly ZONE COUNT]")
	}
	var zone string
	weeks := 1
	if len(args) == 5 {
		var err error
		zone = args[3]
		weeks, err = strconv.Atoi(args[4])
		if args[2] != "--weekly" || zone == "" || err != nil {
			return fmt.Errorf("use --weekly ZONE COUNT")
		}
	}
	plansPath, err := appConfigPath(broadcastPlansFile)
	if err != nil {
		return err
	}
	plans, err := readOptionalJSON[map[string]broadcastPlan](plansPath)
	if err != nil {
		return err
	}
	plan, found := plans[args[0]]
	if !found || !plan.Start.After(now) {
		return fmt.Errorf("choose a future broadcast draft")
	}
	airings, err := broadcastOccurrences(plan, zone, weeks)
	if err != nil {
		return err
	}
	destination, address, err := readBroadcastDestination(args[1])
	if err != nil {
		return err
	}
	destination.URL = address.String()
	rundown, err := readOfflineAuditFile[broadcastRundown](plan.Rundown, 256<<10)
	if err != nil {
		return err
	}
	if rundown.Name != plan.Title || time.Duration(rundown.SlotSeconds)*time.Second != plan.End.Sub(plan.Start) {
		return fmt.Errorf("the rundown changed; update the draft before arming")
	}
	for _, segment := range rundown.Segments {
		if segment.Kind == "live" {
			return fmt.Errorf("unattended broadcasts require a prerecorded rundown")
		}
	}
	root := filepath.Dir(plan.Rundown)
	if err := writeBroadcastRundown(rundown, root, out); err != nil {
		return err
	}
	fmt.Fprintf(out, "Arm %d airing(s) for %s%s?\n", len(airings), address.Host, address.EscapedPath())
	for _, airing := range airings {
		fmt.Fprintf(out, "  %s–%s\n", airing.Start.Format(time.RFC3339), airing.End.Format(time.RFC3339))
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	path, err := appConfigPath(broadcastScheduleFile)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(path), "broadcast-audio-")
	if err != nil {
		return err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(dir)
		}
	}()
	encoded, err := prepareBroadcastAudio(ctx, rundown, root, dir, out)
	if err != nil {
		return err
	}
	digest, err := digestBroadcastAudio(encoded)
	if err != nil {
		return err
	}
	for i := range airings {
		airings[i].Plan, airings[i].Status = args[0], "scheduled"
		airings[i].Destination, airings[i].Artifact, airings[i].Digest = destination, filepath.Base(dir), digest
		airings[i].Recovery = broadcastRecoveryPlan(rundown.Segments)
		airings[i].PublicTitle = rundown.PublicTitle
	}
	keepErr := withStateLock(path, func() error {
		state, err := readOptionalJSON[map[string]broadcastAiring](path)
		if err != nil {
			return err
		}
		if state == nil {
			state = make(map[string]broadcastAiring)
		}
		if len(state)+len(airings) > 5000 {
			return fmt.Errorf("broadcast airing limit reached")
		}
		for _, airing := range airings {
			if !airing.Start.After(time.Now()) {
				return fmt.Errorf("the first start passed during preparation")
			}
			id := broadcastAiringKey(airing)
			if _, exists := state[id]; exists {
				return fmt.Errorf("this airing already has a schedule record")
			}
			for _, prior := range state {
				if (prior.Status == "scheduled" || prior.Status == "sending") &&
					prior.Start.Before(airing.End) && airing.Start.Before(prior.End) {
					return fmt.Errorf("airing overlaps armed broadcast %q", prior.Plan)
				}
			}
			state[id] = airing
		}
		return saveStateJSON(path, state)
	})
	keep = keepErr == nil
	return keepErr
}

func broadcastAiringKey(airing broadcastAiring) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(airing.Plan+"\x00"+airing.Start.UTC().Format(time.RFC3339Nano))))
}

func digestBroadcastAudio(path string) ([32]byte, error) {
	var result [32]byte
	file, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 256<<20 {
		return result, fmt.Errorf("invalid prepared audio")
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, io.LimitReader(file, 256<<20)); err != nil {
		return result, err
	}
	copy(result[:], hash.Sum(nil))
	return result, nil
}

func runDueBroadcast(ctx context.Context, now time.Time, out io.Writer, send func(context.Context, broadcastAiring) error) error {
	path, err := appConfigPath(broadcastScheduleFile)
	if err != nil {
		return err
	}
	return tryStateLock(path+".worker", func() error {
		var chosen string
		var airing broadcastAiring
		if err := withStateLock(path, func() error {
			state, err := readOptionalJSON[map[string]broadcastAiring](path)
			if err != nil {
				return err
			}
			changed := false
			for _, key := range slices.Sorted(maps.Keys(state)) {
				entry := state[key]
				switch {
				case entry.Status == "sending":
					entry.Status = "interrupted"
				case entry.Status == "scheduled" && (!now.Before(entry.End) || now.Sub(entry.Start) > broadcastStartGrace):
					entry.Status = "missed"
				case entry.Status == "scheduled" && !now.Before(entry.Start):
					if chosen == "" || entry.Start.Before(airing.Start) {
						chosen, airing = key, entry
					}
				}
				if entry.Status != state[key].Status {
					state[key], changed = entry, true
				}
			}
			if chosen != "" {
				airing.Status = "sending"
				state[chosen], changed = airing, true
			}
			if changed {
				return saveStateJSON(path, state)
			}
			return nil
		}); err != nil || chosen == "" {
			return err
		}
		fmt.Fprintf(out, "Sending %q · %s\n", airing.Plan, airing.Start.Format(time.RFC3339))
		sendErr := send(ctx, airing)
		err := withStateLock(path, func() error {
			state, err := readOptionalJSON[map[string]broadcastAiring](path)
			if err != nil {
				return err
			}
			entry := state[chosen]
			if entry.Status != "sending" {
				return errStateChanged
			}
			entry.Status = "completed"
			if ctx.Err() != nil {
				entry.Status = "interrupted"
			} else if sendErr != nil {
				entry.Status = "failed"
			}
			state[chosen] = entry
			return saveStateJSON(path, state)
		})
		if err != nil {
			return err
		}
		return sendErr
	})
}

func listBroadcastSchedule(out io.Writer) error {
	path, err := appConfigPath(broadcastScheduleFile)
	if err != nil {
		return err
	}
	state, err := readOptionalJSON[map[string]broadcastAiring](path)
	if err != nil {
		return err
	}
	rows := slices.Collect(maps.Values(state))
	slices.SortFunc(rows, func(a, b broadcastAiring) int { return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.Plan, b.Plan)) })
	for _, airing := range rows {
		fmt.Fprintf(out, "%s · %q · %s\n", airing.Start.Format(time.RFC3339), airing.Plan, airing.Status)
	}
	return nil
}

func cancelBroadcastSchedule(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 2 || args[0] != "cancel" {
		return fmt.Errorf("use dj broadcast-schedule cancel NAME")
	}
	path, err := appConfigPath(broadcastScheduleFile)
	if err != nil {
		return err
	}
	state, err := readOptionalJSON[map[string]broadcastAiring](path)
	if err != nil {
		return err
	}
	keys := []string{}
	for key, entry := range state {
		if entry.Plan == args[1] && entry.Status == "scheduled" {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return fmt.Errorf("no scheduled airings for that name")
	}
	fmt.Fprintf(out, "Cancel %d scheduled airing(s) for %q?\n", len(keys), args[1])
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		current, err := readOptionalJSON[map[string]broadcastAiring](path)
		if err != nil {
			return err
		}
		for _, key := range keys {
			entry := current[key]
			if entry.Status != "scheduled" {
				return errStateChanged
			}
			entry.Status = "canceled"
			current[key] = entry
		}
		return saveStateJSON(path, current)
	})
}

func runBroadcastScheduler(ctx context.Context, args []string, out, diagnostics io.Writer) error {
	watch := len(args) == 1 && args[0] == "--watch"
	if len(args) != 0 && !watch {
		return fmt.Errorf("use dj broadcast-run [--watch]")
	}
	password := providerCredential("broadcast")
	if password == "" || len(password) > 4096 {
		return fmt.Errorf("set %s before launching the broadcast runner", broadcastPasswordEnv)
	}
	send := func(ctx context.Context, airing broadcastAiring) error {
		return sendArmedBroadcast(ctx, airing, password, out)
	}
	for ctx.Err() == nil {
		err := runDueBroadcast(ctx, time.Now(), out, send)
		if !watch {
			return err
		}
		if err != nil {
			fmt.Fprintln(diagnostics, err)
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
	}
	return nil
}

func sendArmedBroadcast(ctx context.Context, airing broadcastAiring, password string, out io.Writer) error {
	if !broadcastArtifactName.MatchString(airing.Artifact) {
		return fmt.Errorf("invalid prepared broadcast reference")
	}
	path, err := appConfigPath(filepath.Join(airing.Artifact, "rundown.ogg"))
	if err != nil {
		return err
	}
	digest, err := digestBroadcastAudio(path)
	if err != nil || digest != airing.Digest {
		return fmt.Errorf("prepared broadcast audio changed or is unavailable")
	}
	destination, address, err := validateBroadcastDestination(airing.Destination)
	if err != nil {
		return err
	}
	return sendRecoverableBroadcast(ctx, path, airing, out, func(ctx context.Context, path string, duration time.Duration) error {
		return sendPreparedBroadcast(ctx, address, destination.Username, password, path, duration, out)
	})
}
