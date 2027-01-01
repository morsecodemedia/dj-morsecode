package main

import (
	"bufio"
	"context"
	"fmt"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

const stationProbeTimeout = 5 * time.Second

func importStation(rawURL string, input io.Reader, out io.Writer) error {
	return importStationWithHomepage(rawURL, "", input, out)
}

func importStationWithHomepage(rawURL, rawHomepage string, input io.Reader, out io.Writer) error {
	return reviewStationImport(rawURL, rawHomepage, bufio.NewScanner(input), out, nil)
}

type stationImportDraft struct {
	Proposal          radio.StationProposal
	NameSuggestion    *radio.FieldEvidence
	RecordingEvidence []string
	Metadata          stationMetadataSuggestions
	Evidence          map[string][]radio.FieldEvidence
	Vocabulary        map[string][]string
}

func prepareStationImport(rawURL, rawHomepage string, out io.Writer, result *directoryStation) (stationImportDraft, error) {
	return prepareStationEvidence(rawURL, rawHomepage, out, result, "")
}

func prepareStationEvidence(rawURL, rawHomepage string, out io.Writer, result *directoryStation, stationID string) (stationImportDraft, error) {
	stream, err := remote.URL(rawURL, nil)
	if err != nil {
		return stationImportDraft{}, err
	}
	address := stream.String()
	if result != nil {
		ctx, cancel := context.WithTimeout(context.Background(), stationProbeTimeout)
		err := remote.CheckPublicHost(ctx, stream.Hostname())
		cancel()
		if err != nil {
			return stationImportDraft{}, err
		}
	}
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return stationImportDraft{}, fmt.Errorf("open station catalog: %w", err)
	}

	stations := catalog.Stations()
	for _, station := range stations {
		if existing, err := radio.ParseStreamURL(station.StreamURL); stationID == "" && err == nil && existing.String() == address {
			return stationImportDraft{}, fmt.Errorf("stream is already in the catalog as %q (%s)", station.Name, station.ID)
		}
	}

	trust := address
	if result != nil {
		trust = ""
	}
	headers, err := inspectStationStream(address, trust)
	if err != nil {
		fmt.Fprintf(out, "Stream metadata unavailable (%q). You can enter details manually.\n", err.Error())
	}
	declaredName, declaredGenre := headers.Get("Icy-Name"), headers.Get("Icy-Genre")
	name := cleanStationName(declaredName)
	if name == "" {
		name = stream.Hostname()
	}
	proposal := radio.StationProposal{
		Name:      name,
		StreamURL: address,
		Genre:     proposedStationGenre(declaredGenre, stations),
		Source: source.ItemRef{
			Source: source.Source{Kind: source.KindManual, URI: address},
			URI:    address,
		},
	}

	tags, moods := stationVocabulary(stations)
	description := headers.Get("Icy-Description")
	if description != "" {
		fmt.Fprintf(out, "Stream description %q\n", description)
	}
	evidence := []stationEvidence{{"ICY genre", declaredGenre}, {"ICY description", description}}
	directoryName := ""
	if result != nil {
		evidence = append(evidence, stationEvidence{result.Source + " tags", result.Tags})
		if region := radio.StationRegion(result.CountryCode); region != "" {
			evidence = append(evidence, stationEvidence{result.Source + " country code", region})
		}
		if cleanStationName(declaredName) == "" && cleanStationName(result.Name) != "" {
			proposal.Name = cleanStationName(result.Name)
			directoryName = result.Source + " name"
		}
		if result.Origin != "" {
			proposal.Source.Source.URI = result.Origin
		}
		if u, err := radio.ParseStreamURL(rawHomepage); err != nil || u.User != nil {
			rawHomepage = ""
		}
		fmt.Fprintf(out, "%s station %q", result.Source, result.Name)
		if result.ID != "" {
			fmt.Fprintf(out, " (%q)", result.ID)
		}
		fmt.Fprintln(out)
		if len(result.OtherSources) > 0 {
			fmt.Fprintf(out, "Also listed by %s\n", strings.Join(result.OtherSources, ", "))
		}
		if details := result.details(); details != "" {
			fmt.Fprintf(out, "Directory details %q\n", details)
		}
	}
	if rawHomepage != "" {
		homepage, err := remote.URL(rawHomepage, nil)
		if err != nil {
			return stationImportDraft{}, fmt.Errorf("homepage: %w", err)
		}
		proposal.Homepage = homepage.String()
		homepageTrust := proposal.Homepage
		if result != nil {
			homepageTrust = ""
		}
		page, err := inspectStationHomepage(proposal.Homepage, homepageTrust)
		if err != nil {
			fmt.Fprintf(out, "Homepage metadata unavailable (%q).\n", err.Error())
		} else {
			for _, detail := range page {
				fmt.Fprintf(out, "%s %q\n", detail.source, detail.text)
			}
			evidence = append(evidence, page...)
		}
	}
	var recordingEvidence []string
	for _, station := range stations {
		if station.ID == stationID && stationID != "" {
			evidence = append(evidence, scheduledStationEvidence(station)...)
			recordingEvidence = qualifiedStationRecordingRows(station.ID, observation.OpenUserListeningSink().RadioListens(), time.Now())
			break
		}
	}
	enrichSample := os.Getenv("DJ_MORSECODE_ENRICH_STATION_SAMPLE") == "1"
	if enrichSample || os.Getenv("DJ_MORSECODE_SAMPLE_STATION") == "1" {
		samples := sampleStationTracks(address, trust)
		recurring := make(map[string]int)
		for _, sample := range samples {
			artist := strings.ToLower(cleanStationName(sample.Artist))
			if artist != "" {
				recurring[artist]++
			}
		}
		for _, sample := range samples {
			artist := strings.ToLower(cleanStationName(sample.Artist))
			if recurring[artist] >= 2 {
				text := fmt.Sprintf("%s appeared on %d sampled tracks", cleanStationName(sample.Artist), recurring[artist])
				evidence = append(evidence, stationEvidence{"Recurring ICY artist", text})
				fmt.Fprintln(out, text)
				delete(recurring, artist)
			}
		}
		for _, sample := range samples {
			fmt.Fprintf(out, "Observed ICY track %q by %q\n", sample.Title, sample.Artist)
			if len(samples) >= 2 {
				evidence = append(evidence, stationEvidence{"Observed ICY track", sample.Artist + " - " + sample.Title})
			}
		}
		if len(samples) < 2 {
			fmt.Fprintln(out, "ICY sample too sparse for classification. At least two distinct artist–title pairs are needed.")
		} else if enrichSample {
			evidence = append(evidence, inspectStationRecordings(samples, out)...)
		}
	}
	var genres, contexts []string
	for _, station := range stations {
		genres = append(genres, station.Genre)
		contexts = append(contexts, station.Contexts...)
	}
	proposal.Tags = evidenceTerms(evidence, tags)
	proposal.Moods = evidenceTerms(evidence, moods)
	proposal.Contexts = evidenceTerms(evidence, contexts)
	if proposal.Genre == "" && declaredGenre == "" {
		if matches := evidenceTerms(evidence, genres); len(matches) == 1 {
			proposal.Genre = matches[0]
		}
	}
	genreMatches := evidenceTerms(evidence, genres)
	genreEvidence := matchedFieldEvidence(genreMatches, evidence)
	for _, detail := range genreEvidence {
		if detail.Value != proposal.Genre {
			fmt.Fprintf(out, "Alternate genre %q from %s (%q)\n", detail.Value, detail.Source, detail.Text)
		}
	}
	evidenceByField := map[string][]radio.FieldEvidence{
		"genre":    genreEvidence,
		"tags":     matchedFieldEvidence(proposal.Tags, evidence),
		"moods":    matchedFieldEvidence(proposal.Moods, evidence),
		"contexts": matchedFieldEvidence(proposal.Contexts, evidence),
	}
	nameSource := "ICY name"
	if cleanStationName(declaredName) == "" {
		nameSource = "Stream hostname"
	}
	nameEvidence := proposal.Name
	if directoryName != "" {
		nameSource = directoryName
		if result.ID != "" {
			nameEvidence += " (" + result.ID + ")"
		}
	}
	evidenceByField["name"] = []radio.FieldEvidence{{Value: proposal.Name, Source: nameSource, Text: nameEvidence}}

	if declaredName != "" {
		fmt.Fprintf(out, "Stream name %q\n", declaredName)
	} else {
		fmt.Fprintf(out, "No stream name reported. Using %q.\n", proposal.Name)
	}
	if declaredGenre != "" {
		fmt.Fprintf(out, "Stream genre %q\n", declaredGenre)
	}
	fmt.Fprintf(out, "Stream URL %q\n", proposal.StreamURL)

	locale := stationLocaleEvidence(evidence)
	if stationID != "" {
		proposal.Language = suggestRefreshLocale(locale["language"], evidenceByField, "language")
		proposal.Region = suggestRefreshLocale(locale["region"], evidenceByField, "region")
		if proposal.Language == "" {
			delete(locale, "language")
		}
		if proposal.Region == "" {
			delete(locale, "region")
		}
	}
	var nameSuggestion *radio.FieldEvidence
	classifier := os.Getenv("DJ_MORSECODE_STATION_CLASSIFIER")
	if classifier != "" {
		classifierEvidence := append(evidence, stationEvidence{"Station name", proposal.Name})
		classifierEvidence = append(classifierEvidence, stationEvidence{"ICY name", declaredName})
		if result != nil {
			classifierEvidence = append(classifierEvidence, stationEvidence{result.Source + " name", result.Name})
		}
		nameSuggestion, err = classifyStation(classifier, &proposal, evidenceByField, classifierEvidence, map[string][]string{
			"genre": genres, "tags": tags, "moods": moods, "contexts": contexts,
			"language": localeValues(locale["language"]), "region": localeValues(locale["region"]),
		})
		if err != nil {
			fmt.Fprintf(out, "Classifier unavailable (%q). Review the existing proposals.\n", err.Error())
		}
	}
	stampStationEvidence(evidenceByField, time.Now())
	if nameSuggestion != nil {
		details := map[string][]radio.FieldEvidence{"name": {*nameSuggestion}}
		stampStationEvidence(details, time.Now())
		*nameSuggestion = details["name"][0]
	}
	return stationImportDraft{Proposal: proposal, NameSuggestion: nameSuggestion, RecordingEvidence: recordingEvidence, Metadata: suggestStationMetadata(proposal.Homepage, headers, result), Evidence: evidenceByField, Vocabulary: map[string][]string{"tags": tags, "moods": moods, "contexts": contexts, "genre": genres}}, nil
}

func reviewStationImport(rawURL, rawHomepage string, scanner *bufio.Scanner, out io.Writer, result *directoryStation) error {
	draft, err := prepareStationImport(rawURL, rawHomepage, out, result)
	if err != nil {
		return err
	}
	proposal := draft.Proposal
	tags, moods, contexts := draft.Vocabulary["tags"], draft.Vocabulary["moods"], draft.Vocabulary["contexts"]
	evidenceByField := draft.Evidence
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	stations := catalog.Stations()
	ids := make(map[string]bool, len(stations))
	for _, station := range stations {
		ids[station.ID] = true
	}
	fields := []struct {
		name string
		get  func() []string
	}{
		{"name", func() []string { return []string{proposal.Name} }},
		{"language", func() []string { return []string{proposal.Language} }},
		{"region", func() []string { return []string{proposal.Region} }},
		{"genre", func() []string { return []string{proposal.Genre} }},
		{"tags", func() []string { return proposal.Tags }},
		{"moods", func() []string { return proposal.Moods }},
		{"contexts", func() []string { return proposal.Contexts }},
		{"energy", func() []string {
			if proposal.Energy == 0 {
				return nil
			}
			return []string{strconv.Itoa(proposal.Energy)}
		}},
	}
	for {
		reviewed := make(map[string][]radio.FieldEvidence)
		fmt.Fprintf(out, "\nProposed station %q (%s)\n", proposal.Name, nextStationID(proposal.Name, ids))
		for _, field := range fields {
			values := field.get()
			label := strings.ToUpper(field.name[:1]) + field.name[1:]
			display := cleanStationName(strings.Join(values, ", "))
			if display == "" {
				display = "unspecified"
			}
			fmt.Fprintf(out, "%s %s\n", label, display)
			for _, value := range values {
				if value == "" {
					continue
				}
				before := len(reviewed[field.name])
				for _, detail := range evidenceByField[field.name] {
					if detail.Value == value {
						reviewed[field.name] = append(reviewed[field.name], detail)
					}
				}
				if len(reviewed[field.name]) == before {
					reviewed[field.name] = append(reviewed[field.name], radio.FieldEvidence{Value: value, Source: "Manual review"})
				}
			}
			for _, entry := range reviewed[field.name] {
				fmt.Fprintf(out, "  %q from %s", entry.Value, entry.Source)
				if entry.ObservedOn != "" {
					fmt.Fprintf(out, " · observed %s · %s", entry.ObservedOn, entry.Reason)
				}
				if entry.Text != "" {
					fmt.Fprintf(out, " (%q)", entry.Text)
				}
				fmt.Fprintln(out)
			}
		}
		if suggested := draft.NameSuggestion; suggested != nil && suggested.Value != proposal.Name {
			fmt.Fprintf(out, "Current name %q • suggested name %q (%s) • u use suggestion\n", proposal.Name, suggested.Value, suggested.Source)
		}
		draft.Proposal = proposal
		for _, row := range draft.metadataRows() {
			fmt.Fprintln(out, row)
		}
		fmt.Fprintln(out, "s save • n name • g genre • a tags • m moods • c contexts • y energy • x clear suggested locale • Enter discard")
		if !scanner.Scan() {
			return scanner.Err()
		}
		switch strings.ToLower(strings.TrimSpace(scanner.Text())) {
		case "":
			return nil
		case "u":
			if suggested := draft.NameSuggestion; suggested != nil {
				proposal.Name = suggested.Value
				evidenceByField["name"] = append(evidenceByField["name"], *suggested)
				draft.NameSuggestion = nil
			}
		case "s":
			draft.metadataEvidence(reviewed)
			stampStationEvidence(reviewed, time.Now())
			station, path, err := saveStationProposal(proposal, reviewed)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Saved %q to %s. Launch DJ MorseCode to tune it.\n", station.Name, path)
			return nil
		case "h", "l", "i", "b":
			draft.toggleMetadata(strings.ToLower(strings.TrimSpace(scanner.Text())))
			proposal = draft.Proposal
		case "x":
			proposal.Language, proposal.Region = "", ""
		case "y":
			fmt.Fprintln(out, "Energy 1–5 (Enter keeps, - clears)")
			if !scanner.Scan() {
				return scanner.Err()
			}
			value := strings.TrimSpace(scanner.Text())
			if value == "-" {
				proposal.Energy = 0
			} else if value != "" {
				if level, err := strconv.Atoi(value); err == nil && level >= 1 && level <= 5 {
					proposal.Energy = level
				} else {
					fmt.Fprintln(out, "Choose an energy from 1 to 5.")
				}
			}
		case "n", "g", "e":
			choice := strings.ToLower(strings.TrimSpace(scanner.Text()))
			if choice != "g" {
				fmt.Fprintln(out, "Station name (Enter keeps the current name)")
				if !scanner.Scan() {
					return scanner.Err()
				}
				if name := cleanStationName(scanner.Text()); name != "" {
					proposal.Name = name
				}
			}
			if choice != "n" {
				fmt.Fprintln(out, "Genre (Enter keeps the current genre, - clears it)")
				if !scanner.Scan() {
					return scanner.Err()
				}
				switch value := cleanStationName(scanner.Text()); value {
				case "-":
					proposal.Genre = ""
				case "":
				default:
					proposal.Genre = value
					if canonical := catalogGenre(value, stations); canonical != "" {
						proposal.Genre = canonical
					}
				}
			}
		case "a", "m", "c", "t":
			choice := strings.ToLower(strings.TrimSpace(scanner.Text()))
			for _, field := range []struct {
				key, name  string
				target     *[]string
				vocabulary []string
			}{
				{"a", "Tags", &proposal.Tags, tags}, {"m", "Moods", &proposal.Moods, moods}, {"c", "Contexts", &proposal.Contexts, contexts},
			} {
				if choice != field.key && !(choice == "t" && field.key != "c") {
					continue
				}
				fmt.Fprintf(out, "%s (comma-separated, Enter keeps, - clears)\n", field.name)
				if !scanner.Scan() {
					return scanner.Err()
				}
				*field.target = editTerms(scanner.Text(), *field.target, field.vocabulary, out)
			}

		default:
			fmt.Fprintln(out, "Choose a listed field, s, or Enter.")
		}
	}
}

func inspectStationStream(address, origin string) (http.Header, error) {
	client := remote.Client(stationProbeTimeout, origin)
	defer client.CloseIdleConnections()
	result, err := probeStationStream(client, address)
	return result.Header, err
}

func proposedStationGenre(declared string, stations []radio.Station) string {
	if genre := catalogGenre(declared, stations); genre != "" {
		return genre
	}
	var selected string
	for _, label := range strings.FieldsFunc(declared, func(r rune) bool {
		return r == ',' || r == ';' || r == '/' || r == '|'
	}) {
		genre := catalogGenre(label, stations)
		if genre == "" {
			continue
		}
		if selected != "" && selected != genre {
			return ""
		}
		selected = genre
	}
	return selected
}

func catalogGenre(value string, stations []radio.Station) string {
	value = strings.TrimSpace(value)
	if value != "" {
		for _, station := range stations {
			if genre := strings.TrimSpace(station.Genre); strings.EqualFold(value, genre) {
				return genre
			}
		}
	}
	return ""
}

type stationEvidence struct{ source, text string }

func evidenceTerms(evidence []stationEvidence, vocabulary []string) []string {
	var terms []string
	for _, item := range evidence {
		for _, term := range termsInEvidence(item.text, vocabulary) {
			if !slices.Contains(terms, term) {
				terms = append(terms, term)
			}
		}
	}
	return terms
}

func matchedFieldEvidence(values []string, evidence []stationEvidence) []radio.FieldEvidence {
	var result []radio.FieldEvidence
	for _, value := range values {
		for _, item := range evidence {
			if len(termsInEvidence(item.text, []string{value})) > 0 {
				text := cleanStationName(item.text)
				result = append(result, radio.FieldEvidence{Value: value, Source: item.source, Text: text})
			}
		}
	}
	return result
}

func saveStationProposal(proposal radio.StationProposal, reviewed map[string][]radio.FieldEvidence) (radio.Station, string, error) {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return radio.Station{}, "", err
	}
	existing := catalog.Stations()
	ids := make(map[string]bool, len(existing))
	for _, station := range existing {
		ids[station.ID] = true
	}
	station := radio.Station{
		ID: nextStationID(proposal.Name, ids), Name: proposal.Name, StreamURL: proposal.StreamURL,
		Genre: proposal.Genre, Language: proposal.Language, Region: proposal.Region, ImportedFrom: proposal.Source.Source.URI, Homepage: proposal.Homepage,
		Tags: proposal.Tags, Moods: proposal.Moods, Contexts: proposal.Contexts, Energy: proposal.Energy, ClassificationEvidence: reviewed,
		BackupURLs: proposal.BackupURLs, EndpointMetadata: proposal.EndpointMetadata,
	}
	return station, catalog.Path(), catalog.Add([]radio.Station{station})
}
