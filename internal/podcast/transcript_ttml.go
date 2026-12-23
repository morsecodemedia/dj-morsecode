package podcast

import (
	"cmp"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

const ttmlNamespace = "http://www.w3.org/ns/ttml"
const ttmlMetadata = ttmlNamespace + "#metadata"
const ttmlParameters = ttmlNamespace + "#parameter"

type ttmlNode struct {
	name                xml.Name
	begin, agent, id    string
	timeBase, container string
	children            []ttmlNode
	text                string
}

func parseTTMLTranscript(content string) (Transcript, error) {
	decoder := xml.NewDecoder(strings.NewReader(content))
	var root ttmlNode
	var stack []*ttmlNode
	frameRate := 30.0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Transcript{}, err
		}
		switch token := token.(type) {
		case xml.StartElement:
			if len(stack) >= 64 {
				return Transcript{}, errors.New("TTML nesting exceeds limit")
			}
			node := ttmlNode{name: token.Name}
			var multiplier string
			for _, attr := range token.Attr {
				switch attr.Name {
				case xml.Name{Local: "begin"}:
					node.begin = attr.Value
				case xml.Name{Local: "timeContainer"}:
					node.container = attr.Value
				case xml.Name{Space: ttmlMetadata, Local: "agent"}:
					node.agent = attr.Value
				case xml.Name{Space: "http://www.w3.org/XML/1998/namespace", Local: "id"}:
					node.id = attr.Value
				case xml.Name{Space: ttmlParameters, Local: "timeBase"}:
					node.timeBase = attr.Value
				case xml.Name{Space: ttmlParameters, Local: "frameRate"}:
					if len(stack) == 0 {
						if rate, err := strconv.ParseFloat(attr.Value, 64); err == nil && rate > 0 && rate <= 1000 {
							frameRate = rate
						}
					}
				case xml.Name{Space: ttmlParameters, Local: "frameRateMultiplier"}:
					multiplier = attr.Value
				}
			}
			if len(stack) == 0 {
				if root.name.Local != "" || node.name != (xml.Name{Space: ttmlNamespace, Local: "tt"}) {
					return Transcript{}, errors.New("invalid TTML root")
				}
				if node.timeBase != "" && node.timeBase != "media" {
					return Transcript{}, errors.New("unsupported TTML time base")
				}
				factors := strings.Fields(multiplier)
				if len(factors) == 2 {
					num, e1 := strconv.Atoi(factors[0])
					den, e2 := strconv.Atoi(factors[1])
					if e1 != nil || e2 != nil || num < 1 || den < 1 {
						return Transcript{}, errors.New("invalid TTML frame rate")
					}
					frameRate *= float64(num) / float64(den)
				}
				root = node
				stack = append(stack, &root)
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
				stack = append(stack, &parent.children[len(parent.children)-1])
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, ttmlNode{text: string(token)})
			}
		}
	}
	if root.name.Local == "" {
		return Transcript{}, errors.New("empty TTML")
	}
	names := make(map[string]string)
	var agents func(ttmlNode)
	agents = func(n ttmlNode) {
		if n.name == (xml.Name{Space: ttmlMetadata, Local: "agent"}) && n.id != "" {
			for _, child := range n.children {
				if child.name == (xml.Name{Space: ttmlMetadata, Local: "name"}) {
					names[n.id] = ttmlText(child)
					break
				}
			}
		}
		for _, child := range n.children {
			agents(child)
		}
	}
	agents(root)
	result := Transcript{Timed: true}
	var walk func(ttmlNode, time.Duration, bool, string) error
	walk = func(n ttmlNode, current time.Duration, timed bool, agent string) error {
		if n.name.Space != ttmlNamespace || n.name.Local == "head" {
			return nil
		}
		if n.container == "seq" {
			return errors.New("sequential TTML timing is unsupported")
		}
		if n.begin != "" {
			offset, ok := ttmlTime(n.begin, frameRate)
			if !ok {
				return errors.New("unsupported TTML cue timing")
			}
			current, timed = current+offset, true
		}
		if n.agent != "" {
			agent = n.agent
		}
		if n.name.Local == "p" {
			text := ttmlText(n)
			if text != "" && timed {
				if agent == "" {
					for _, child := range n.children {
						if child.agent != "" {
							agent = child.agent
							break
						}
					}
				}
				result.Cues = append(result.Cues, Cue{Start: current, Text: text, Speaker: names[strings.TrimPrefix(agent, "#")]})
			}
			return nil
		}
		for _, child := range n.children {
			if err := walk(child, current, timed, agent); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, 0, false, ""); err != nil {
		return Transcript{}, err
	}
	slices.SortStableFunc(result.Cues, func(a, b Cue) int { return cmp.Compare(a.Start, b.Start) })
	return result, nil
}

func ttmlText(node ttmlNode) string {
	var text strings.Builder
	var walk func(ttmlNode)
	walk = func(n ttmlNode) {
		if n.name == (xml.Name{Space: ttmlNamespace, Local: "br"}) {
			text.WriteByte(' ')
		}
		text.WriteString(n.text)
		for _, child := range n.children {
			walk(child)
		}
	}
	walk(node)
	return strings.Join(strings.Fields(text.String()), " ")
}

func ttmlTime(value string, frameRate float64) (time.Duration, bool) {
	if at, ok := parseCueTime(value); ok {
		return at, true
	}
	if parts := strings.Split(value, ":"); len(parts) == 4 {
		base, ok := parseCueTime(strings.Join(parts[:3], ":"))
		frames, err := strconv.ParseFloat(parts[3], 64)
		if ok && err == nil && frames >= 0 && frames < math.Ceil(frameRate) {
			return base + time.Duration(frames/frameRate*float64(time.Second)), true
		}
		return 0, false
	}
	for _, unit := range []struct {
		suffix  string
		seconds float64
	}{{"ms", .001}, {"s", 1}, {"m", 60}, {"h", 3600}, {"f", 1 / frameRate}} {
		number, ok := strings.CutSuffix(value, unit.suffix)
		if !ok {
			continue
		}
		amount, err := strconv.ParseFloat(number, 64)
		seconds := amount * unit.seconds
		if err == nil && seconds >= 0 && seconds < 1e8 {
			return time.Duration(seconds * float64(time.Second)), true
		}
	}
	return 0, false
}
