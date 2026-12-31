package podcast

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

func parseHTMLTranscript(content string) (Transcript, error) {
	doc, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return Transcript{}, err
	}
	if result := parsePodloveHTMLTranscript(doc); len(result.Cues) > 0 {
		return result, nil
	}
	result := Transcript{}
	var start, end time.Duration
	var hasTime bool
	var speaker string
	var paragraph strings.Builder
	var inParagraph bool
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.TextNode && inParagraph {
			paragraph.WriteString(node.Data)
			return
		}
		switch node.Data {
		case "head", "script", "style", "template", "nav", "footer":
			if node.Type == html.ElementNode {
				return
			}
		case "cite", "time":
			if node.Type == html.ElementNode {
				text := strings.TrimSpace(transcriptNodeText(node))
				if node.Data == "cite" {
					speaker = strings.TrimSuffix(text, ":")
				} else {
					value := text
					for _, attr := range node.Attr {
						if attr.Key == "datetime" || attr.Key == "data-start" {
							value = attr.Val
							break
						}
					}
					start, hasTime = parseHTMLMediaTime(value, false)
				}
				return
			}
		case "br":
			if node.Type == html.ElementNode && inParagraph {
				paragraph.WriteByte(' ')
			}
		}
		block := node.Type == html.ElementNode && (node.Data == "p" || node.Data == "li") && !inParagraph
		if block {
			inParagraph = true
			for _, attr := range node.Attr {
				switch attr.Key {
				case "data-start", "data-time":
					if at, ok := parseHTMLMediaTime(attr.Val, true); ok {
						start, hasTime = at, true
					}
				case "data-end":
					end, _ = parseHTMLMediaTime(attr.Val, true)
				case "data-speaker":
					speaker = strings.TrimSpace(attr.Val)
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
		if !block {
			return
		}
		inParagraph = false
		text := strings.Join(strings.Fields(paragraph.String()), " ")
		paragraph.Reset()
		cue := Cue{Start: start, Text: text, Speaker: speaker, Untimed: !hasTime}
		if hasTime && end > start {
			cue.End = end
		}
		timed := hasTime
		start, end, hasTime, speaker = 0, 0, false, ""
		if text == "" {
			return
		}
		if cue.Speaker != "" {
			cue.Text = cue.Speaker + ": " + cue.Text
		}
		result.Cues = append(result.Cues, cue)
		result.Timed = result.Timed || timed
	}
	walk(doc)
	if !result.Timed {
		for i := range result.Cues {
			result.Cues[i].Start, result.Cues[i].End = 0, 0
		}
	}
	return result, nil
}

// Podlove Publisher's transcript shortcode emits speaker groups and individual
// spoken lines, as seen in the Forschergeist publisher's episode pages.
func parsePodloveHTMLTranscript(doc *html.Node) Transcript {
	var result Transcript
	for element := range doc.Descendants() {
		if !transcriptHTMLClass(element, "ts-group") {
			continue
		}
		var speaker string
		var at time.Duration
		var timed bool
		for node := range element.Descendants() {
			switch {
			case transcriptHTMLClass(node, "ts-speaker"):
				speaker = strings.TrimSuffix(strings.TrimSpace(transcriptNodeText(node)), ":")
			case transcriptHTMLClass(node, "ts-time"):
				at, timed = parseHTMLMediaTime(transcriptNodeText(node), false)
			case transcriptHTMLClass(node, "ts-line"):
				line := strings.Join(strings.Fields(transcriptNodeText(node)), " ")
				if line != "" {
					result.Cues = append(result.Cues, Cue{Start: at, Text: line, Speaker: speaker, Untimed: !timed})
					result.Timed = result.Timed || timed
				}
				at, timed = 0, false
			}
		}
	}
	return result
}

func transcriptHTMLClass(node *html.Node, name string) bool {
	if node.Type != html.ElementNode {
		return false
	}
	for _, attr := range node.Attr {
		if attr.Key == "class" {
			for class := range strings.FieldsSeq(attr.Val) {
				if class == name {
					return true
				}
			}
		}
	}
	return false
}

var htmlDurationPattern = regexp.MustCompile(`^PT(?:([0-9]+)H)?(?:([0-9]+)M)?(?:([0-9]+(?:\.[0-9]+)?)S)?$`)

func parseHTMLMediaTime(value string, allowNumeric bool) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if at, ok := parseCueTime(value); ok {
		return at, true
	}
	var seconds float64
	if match := htmlDurationPattern.FindStringSubmatch(value); len(match) > 0 && value != "PT" {
		for i, unit := range []float64{3600, 60, 1} {
			if match[i+1] == "" {
				continue
			}
			part, err := strconv.ParseFloat(match[i+1], 64)
			if err != nil {
				return 0, false
			}
			seconds += unit * part
		}
	} else if allowNumeric {
		var err error
		seconds, err = strconv.ParseFloat(value, 64)
		if err != nil {
			return 0, false
		}
	} else {
		return 0, false
	}
	if !(seconds >= 0 && seconds < 1e8) {
		return 0, false
	}
	return time.Duration(seconds * float64(time.Second)), true
}

func transcriptNodeText(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	var text strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		text.WriteString(transcriptNodeText(child))
	}
	return text.String()
}
