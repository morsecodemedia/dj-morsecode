package main

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func reviewCatalogHistory(in io.Reader, out io.Writer) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	history, err := catalog.History()
	if err != nil {
		return err
	}
	if len(history) == 0 {
		_, err = fmt.Fprintln(out, "No catalog change history yet.")
		return err
	}
	for i, entry := range history {
		fmt.Fprintf(out, "%d  %s · %s · %d changes\n", i+1, entry.At.Local().Format("Jan 2 15:04"), entry.Source, len(entry.Fields))
	}
	scanner := bufio.NewScanner(in)
	fmt.Fprintln(out, "Enter a change number to review, or Enter to close.")
	if !scanner.Scan() {
		return scanner.Err()
	}
	choice := strings.TrimSpace(scanner.Text())
	if choice == "" {
		return nil
	}
	index, err := strconv.Atoi(choice)
	if err != nil || index < 1 || index > len(history) {
		return fmt.Errorf("choose a listed change number")
	}
	entry := history[index-1]
	for i, field := range entry.Fields {
		name := field.Field
		if name == "" {
			name = "station record"
		}
		fmt.Fprintf(out, "%d  %s · %s\n   %s → %s\n", i+1, field.StationID, name, jsonField(field.After), jsonField(field.Before))
	}
	fmt.Fprintln(out, "Enter the field numbers to restore, separated by spaces, or Enter to close.")
	if !scanner.Scan() {
		return scanner.Err()
	}
	var selected []int
	var changes []radio.CatalogFieldChange
	for _, word := range strings.Fields(scanner.Text()) {
		i, err := strconv.Atoi(word)
		if err != nil || i < 1 || i > len(entry.Fields) {
			return fmt.Errorf("choose a listed field number")
		}
		if !slices.Contains(selected, i) {
			selected = append(selected, i)
			changes = append(changes, entry.Fields[i-1])
		}
	}
	if len(changes) == 0 {
		return nil
	}
	fmt.Fprintf(out, "Restore %d selected fields? Type yes to confirm.\n", len(changes))
	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "yes" {
		return scanner.Err()
	}
	if err := catalog.RollbackFields(changes); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Catalog changes restored. Relaunch to apply them.")
	return err
}
