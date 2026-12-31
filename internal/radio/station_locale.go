package radio

import (
	"strings"

	"golang.org/x/text/language"
)

func StationLanguage(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 64 {
		return ""
	}
	tag, err := language.Parse(value)
	if err != nil || tag == language.Und {
		return ""
	}
	return tag.String()
}

func StationRegion(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	region, err := language.ParseRegion(value)
	if err != nil || len(value) != 2 || !region.IsCountry() || region.String() != value {
		return ""
	}
	return value
}
