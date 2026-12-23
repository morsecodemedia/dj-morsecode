package podcast

import (
	"strings"
	"time"

	"golang.org/x/net/html"
)

func parseHTMLTranscript(content string) (Transcript, error) {
	doc, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return Transcript{}, err
	}
	result := Transcript{Timed: true}
	var start time.Duration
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
					start, hasTime = parseCueTime(text)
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
		if text == "" {
			return
		}
		if speaker != "" {
			text = speaker + ": " + text
		}
		result.Cues = append(result.Cues, Cue{Start: start, Text: text, Speaker: speaker})
		result.Timed = result.Timed && hasTime
		start, hasTime, speaker = 0, false, ""
	}
	walk(doc)
	if !result.Timed {
		for i := range result.Cues {
			result.Cues[i].Start = 0
		}
	}
	return result, nil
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
