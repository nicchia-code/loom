package categorizer

import "strings"

var keywordRules = map[string]string{
	"coffee":     "food",
	"restaurant": "food",
	"grocery":    "food",
	"uber":       "transport",
	"metro":      "transport",
	"train":      "transport",
	"aws":        "cloud",
	"github":     "software",
	"hotel":      "travel",
	"flight":     "travel",
}

func Categorize(description string) string {
	lower := strings.ToLower(description)
	for kw, cat := range keywordRules {
		if strings.Contains(lower, kw) {
			return cat
		}
	}
	return "uncategorized"
}
