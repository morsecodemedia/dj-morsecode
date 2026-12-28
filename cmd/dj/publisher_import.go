package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func importPublisherHomepage(homepage string, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), stationProbeTimeout)
	defer cancel()
	results, err := searchStationHomepage(ctx, "", homepage)
	if err != nil {
		return err
	}
	if len(results.Stations) == 0 {
		fmt.Fprintln(out, "No audio links found on this publisher page.")
		return nil
	}
	for i, candidate := range results.Stations {
		fmt.Fprintf(out, "%d  %q · %s\n", i+1, candidate.Name, candidate.URL)
	}
	fmt.Fprintln(out, "Choose a link to review, or press Enter to exit.")
	scanner := bufio.NewScanner(in)
	if !scanner.Scan() {
		return scanner.Err()
	}
	choice := strings.TrimSpace(scanner.Text())
	if choice == "" {
		return nil
	}
	index, err := strconv.Atoi(choice)
	if err != nil || index < 1 || index > len(results.Stations) {
		return fmt.Errorf("choose a listed link")
	}
	candidate := results.Stations[index-1]
	return reviewStationImport(candidate.URL, candidate.Homepage, scanner, out, &candidate)
}
