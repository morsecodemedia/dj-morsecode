package podcast

import (
	"cmp"
	"encoding/xml"
	"errors"
	"slices"
	"strings"
)

func parsePodloveTranscript(content string) (Transcript, error) {
	var doc struct {
		XMLName  xml.Name `xml:"http://podlove.org/simple-transcripts transcripts"`
		Speeches []struct {
			Speaker string `xml:"http://podlove.org/simple-transcripts speaker"`
			Items   []struct {
				Start string `xml:"start,attr"`
				Text  string `xml:",chardata"`
			} `xml:"http://podlove.org/simple-transcripts item"`
		} `xml:"http://podlove.org/simple-transcripts speech"`
	}
	if err := xml.Unmarshal([]byte(content), &doc); err != nil {
		return Transcript{}, errors.New("unsupported publisher transcript XML")
	}
	result := Transcript{Timed: true}
	for _, speech := range doc.Speeches {
		for _, item := range speech.Items {
			if at, ok := parseCueTime(item.Start); ok && strings.TrimSpace(item.Text) != "" {
				result.Cues = append(result.Cues, Cue{Start: at, Text: strings.TrimSpace(item.Text), Speaker: strings.TrimSpace(speech.Speaker)})
			}
		}
	}
	slices.SortStableFunc(result.Cues, func(a, b Cue) int { return cmp.Compare(a.Start, b.Start) })
	return result, nil
}
