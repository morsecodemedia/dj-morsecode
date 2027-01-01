package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"golang.org/x/net/html"
)

func inspectStationHomepage(address, origin string) ([]stationEvidence, error) {
	client := remote.Client(stationProbeTimeout, origin)
	defer client.CloseIdleConnections()
	response, err := client.Get(address)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	content, err := remote.ReadLimit(response.Body, 256<<10)
	if err != nil {
		return nil, err
	}
	return homepageClassification(content), nil
}

func homepageClassification(content []byte) []stationEvidence {
	doc, err := html.Parse(bytes.NewReader(content))
	if err != nil {
		return nil
	}
	var evidence []stationEvidence
	var title, description string
	add := func(source, value string) {
		value = cleanStationName(value)
		if value != "" && len(evidence) < 24 {
			runes := []rune(value)
			entry := stationEvidence{source, string(runes[:min(len(runes), 400)])}
			if !slices.Contains(evidence, entry) {
				evidence = append(evidence, entry)
			}
		}
	}
	var metadata func(any, int)
	metadata = func(node any, depth int) {
		if depth > 10 || len(evidence) >= 24 {
			return
		}
		switch node := node.(type) {
		case []any:
			for _, item := range node {
				metadata(item, depth+1)
			}
		case map[string]any:
			for _, kind := range metadataStrings(node["@type"]) {
				if _, name, exists := strings.Cut(kind, "schema.org/"); exists {
					kind = name
				}
				switch kind {
				case "RadioStation", "BroadcastService":
					for _, field := range []string{"description", "genre"} {
						for _, value := range metadataStrings(node[field]) {
							add("Homepage JSON-LD "+field, value)
						}
					}
				}
				if kind == "RadioStation" {
					if address, ok := node["address"].(map[string]any); ok {
						for _, country := range metadataStrings(address["addressCountry"]) {
							if code := radio.StationRegion(country); code != "" {
								add("Publisher station address country code", code)
							}
						}
					}
				}
			}
			for _, key := range []string{"@graph", "mainEntity", "broadcastAffiliateOf"} {
				metadata(node[key], depth+1)
			}
		}
	}
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "html":
				if lang := radio.StationLanguage(homepageAttr(node, "lang")); lang != "" {
					add("Publisher HTML language", lang)
				}
			case "title":
				if node.FirstChild != nil {
					title = node.FirstChild.Data
				}
			case "meta":
				content := homepageAttr(node, "content")
				if strings.EqualFold(homepageAttr(node, "name"), "description") {
					if description == "" {
						description = content
					}
				}
				if strings.EqualFold(homepageAttr(node, "property"), "og:description") {
					add("Homepage Open Graph description", content)
				}
			case "script":
				if strings.EqualFold(strings.TrimSpace(homepageAttr(node, "type")), "application/ld+json") && node.FirstChild != nil {
					var data any
					if json.Unmarshal([]byte(node.FirstChild.Data), &data) == nil {
						metadata(data, 0)
					}
				}
			case "template":
				return
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	add("Homepage title and description", title+" "+description)
	return evidence
}

func homepageAttr(node *html.Node, key string) string {
	for _, attr := range node.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func metadataStrings(value any) []string {
	switch value := value.(type) {
	case string:
		return []string{value}
	case []any:
		var texts []string
		for _, item := range value {
			if text, ok := item.(string); ok {
				texts = append(texts, text)
			}
		}
		return texts
	}
	return nil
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
