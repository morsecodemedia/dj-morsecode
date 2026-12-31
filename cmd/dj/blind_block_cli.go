package main

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"
)

func manageBlindBlocks(args []string, in io.Reader, out io.Writer, now time.Time) error {
	path, err := appConfigPath("schedule-blind-blocks.json")
	if err != nil {
		return err
	}
	blocks, err := readOptionalJSON[[]scheduleBlindBlock](path)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		for i, b := range blocks {
			if b.Start.IsZero() {
				fmt.Fprintf(out, "%d · %v %s–%s", i+1, b.Weekdays, b.From, b.Until)
			} else {
				fmt.Fprintf(out, "%d · %s–%s", i+1, b.Start.Format(time.RFC3339), b.End.Format(time.RFC3339))
			}
			fmt.Fprintf(out, " · %d%% music · libraries %q · collection %q\n", b.MusicPercent, b.MusicLibraries, b.Collection)
		}
		return nil
	}
	if len(args) == 1 && args[0] == "preview" {
		state, err := (model{}).preparePlaySchedule(now)
		if err != nil {
			return err
		}
		for _, row := range state.Slots {
			if row.Blind != nil {
				fmt.Fprintf(out, "%s–%s · %d%% music · %q\n", row.Start.In(now.Location()).Format("15:04"), row.End.In(now.Location()).Format("15:04"), row.Blind.MusicPercent, row.Blind.MusicLibraries)
			}
		}
		return nil
	}
	if len(args) != 2 {
		return fmt.Errorf("use blind-blocks [preview | add FILE.json | remove NUMBER]")
	}
	next := slices.Clone(blocks)
	switch args[0] {
	case "add":
		block, err := readOfflineAuditFile[scheduleBlindBlock](args[1], 16<<10)
		if err != nil {
			return err
		}
		if _, _, _, err := blindBlockWindow(block, now); err != nil {
			return err
		}
		if len(next) >= 100 {
			return fmt.Errorf("the schedule already has 100 Blind Blocks")
		}
		next = append(next, block)
		fmt.Fprintf(out, "Add Blind Block with %d%% music, libraries %q, and collection %q?\n", block.MusicPercent, block.MusicLibraries, block.Collection)
	case "remove":
		i, err := strconv.Atoi(args[1])
		if err != nil || i < 1 || i > len(next) {
			return fmt.Errorf("choose a block number from blind-blocks")
		}
		next = slices.Delete(next, i-1, i)
		fmt.Fprintf(out, "Remove Blind Block %d?\n", i)
	default:
		return fmt.Errorf("choose preview, add, or remove")
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return saveReviewedPreference(path, func() ([]scheduleBlindBlock, error) { return readOptionalJSON[[]scheduleBlindBlock](path) }, blocks, next)
}
