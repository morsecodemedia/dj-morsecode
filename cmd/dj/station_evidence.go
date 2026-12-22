package main

import (
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"html"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

var (
	pageTitle = regexp.MustCompile(`(?is)<title\b[^>]*>([^<]*)</title\s*>`)
	pageMeta  = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	pageAttr  = regexp.MustCompile(`(?i)([\w:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
)

func inspectStationHomepage(address, origin string) (string, error) {
	client := remote.Client(stationProbeTimeout, origin)
	defer client.CloseIdleConnections()
	response, err := client.Get(address)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %d", response.StatusCode)
	}
	content, err := remote.ReadLimit(response.Body, 256<<10)
	if err != nil {
		return "", err
	}
	var evidence []string
	if title := pageTitle.FindSubmatch(content); title != nil {
		evidence = append(evidence, string(title[1]))
	}
	for _, tag := range pageMeta.FindAll(content, -1) {
		var name, value string
		for _, attr := range pageAttr.FindAllSubmatch(tag, -1) {
			switch strings.ToLower(string(attr[1])) {
			case "name":
				name = strings.ToLower(string(attr[2]) + string(attr[3]) + string(attr[4]))
			case "content":
				value = string(attr[2]) + string(attr[3]) + string(attr[4])
			}
		}
		if name == "description" && value != "" {
			evidence = append(evidence, value)
			break
		}
	}
	return cleanStationName(html.UnescapeString(strings.Join(evidence, " "))), nil
}

func stationVocabulary(stations []radio.Station) (tags, moods []string) {
	for _, station := range stations {
		tags = append(tags, station.Tags...)
		moods = append(moods, station.Moods...)
	}
	return tags, moods
}

func termsInEvidence(evidence string, choices []string) []string {
	words := func(value string) string {
		return " " + strings.Join(strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r)
		}), " ") + " "
	}
	text := words(evidence)
	var terms []string
	for _, choice := range choices {
		if phrase := words(choice); phrase != "  " && strings.Contains(text, phrase) {
			if !slices.ContainsFunc(terms, func(existing string) bool { return strings.EqualFold(existing, choice) }) {
				terms = append(terms, choice)
			}
		}
	}
	return terms
}

func editTerms(input string, prior, vocabulary []string, out io.Writer) []string {
	switch strings.TrimSpace(input) {
	case "":
		return prior
	case "-":
		return nil
	}
	var terms []string
	for _, value := range strings.Split(input, ",") {
		index := slices.IndexFunc(vocabulary, func(term string) bool {
			return strings.EqualFold(term, strings.TrimSpace(value))
		})
		if index < 0 {
			fmt.Fprintf(out, "Unknown catalog term %q. Keeping the previous values.\n", strings.TrimSpace(value))
			return prior
		}
		if !slices.Contains(terms, vocabulary[index]) {
			terms = append(terms, vocabulary[index])
		}
	}
	return terms
}
