package main

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

type scheduleAuditEntry struct {
	Rule   djScheduleRule
	Next   *time.Time `json:",omitempty"`
	Issues []string   `json:",omitempty"`
}

func auditScheduleRules(rules []djScheduleRule, sets, profiles []string, now time.Time) []scheduleAuditEntry {
	result := make([]scheduleAuditEntry, len(rules))
	type slot struct {
		Day   time.Weekday
		Clock string
	}
	first := make(map[slot]int)
	for index, rule := range rules {
		entry := &result[index]
		entry.Rule = rule
		clock, err := time.Parse("15:04", rule.At)
		if err != nil || clock.Format("15:04") != rule.At {
			entry.Issues = append(entry.Issues, "time must be in 24-hour HH:MM form")
		}
		var days []time.Weekday
		for _, text := range rule.Days {
			day, valid := scheduleWeekday(text)
			if !valid {
				entry.Issues = append(entry.Issues, fmt.Sprintf("invalid weekday %q", text))
			} else if !slices.Contains(days, day) {
				days = append(days, day)
			}
		}
		if len(days) == 0 {
			entry.Issues = append(entry.Issues, "no valid weekdays")
		}
		switch {
		case (rule.Set == "") == (rule.Profile == ""):
			entry.Issues = append(entry.Issues, "choose exactly one saved set or listening profile")
		case rule.Set != "" && !slices.ContainsFunc(sets, func(name string) bool { return strings.EqualFold(name, rule.Set) }):
			entry.Issues = append(entry.Issues, fmt.Sprintf("saved set %q was not found", rule.Set))
		case rule.Profile != "" && !slices.ContainsFunc(profiles, func(name string) bool { return strings.EqualFold(name, rule.Profile) }):
			entry.Issues = append(entry.Issues, fmt.Sprintf("listening profile %q was not found", rule.Profile))
		}
		if len(entry.Issues) > 0 {
			continue
		}
		next, ok := nextDJOccurrence(rule, now)
		if ok {
			entry.Next = &next
		}
		if !rule.AutoStart || !rule.Once.IsZero() {
			continue
		}
		for _, day := range days {
			key := slot{day, rule.At}
			if prior, exists := first[key]; exists {
				entry.Issues = append(entry.Issues, fmt.Sprintf("%s at %s overlaps auto-start rule %d", day, rule.At, prior+1))
				priorEntry := &result[prior]
				priorEntry.Issues = append(priorEntry.Issues, fmt.Sprintf("%s at %s overlaps auto-start rule %d", day, rule.At, index+1))
			} else {
				first[key] = index
			}
		}
	}
	for i, rule := range rules {
		if !rule.AutoStart || rule.Once.IsZero() || rule.Once.Before(now) {
			continue
		}
		for j, other := range rules {
			if i == j || !other.AutoStart || !other.Once.IsZero() && j < i {
				continue
			}
			if at, ok := nextDJOccurrence(other, rule.Once.In(now.Location())); ok && at.Equal(rule.Once) {
				result[i].Issues = append(result[i].Issues, fmt.Sprintf("One-off start overlaps auto-start rule %d", j+1))
				result[j].Issues = append(result[j].Issues, fmt.Sprintf("Overlaps one-off auto-start rule %d", i+1))
			}
		}
	}

	return result
}

func scheduleWeekday(raw string) (time.Weekday, bool) {
	for i := range 7 {
		day := time.Weekday(i)
		name := day.String()
		if strings.EqualFold(raw, name) || strings.EqualFold(raw, name[:3]) {
			return day, true
		}
	}
	return 0, false
}

func printScheduleAudit(structured bool, out io.Writer) error {
	rules, err := readDJSchedule()
	if err != nil {
		return err
	}
	var setNames, profileNames []string
	if len(rules) > 0 {
		dir, err := djSetFolder()
		if err != nil {
			return err
		}
		sets, err := readSavedDJSets(dir)
		if err != nil {
			return err
		}
		for _, set := range sets {
			setNames = append(setNames, set.Name)
		}
		path, err := listeningProfilesPath()
		if err != nil {
			return err
		}
		profiles, err := readOptionalJSON[[]listeningProfile](path)
		if err != nil {
			return err
		}
		for _, profile := range profiles {
			profileNames = append(profileNames, profile.Name)
		}
	}
	result := auditScheduleRules(rules, setNames, profileNames, time.Now().Local())
	if structured {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(result)
	}
	if len(result) == 0 {
		fmt.Fprintln(out, "No DJ schedule rules configured.")
	}
	for index, entry := range result {
		fmt.Fprintf(out, "Rule %d · %q %q", index+1, entry.Rule.Set, entry.Rule.Profile)
		if entry.Next != nil {
			fmt.Fprintf(out, " · %s", entry.Next.Format(time.RFC3339))
		}
		fmt.Fprintln(out)
		for _, issue := range entry.Issues {
			fmt.Fprintln(out, "  "+issue)
		}
	}
	return nil
}
