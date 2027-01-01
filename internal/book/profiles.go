package book

import "strings"

var publicationProfiles = map[string]string{
	"technical": "technical",
	"academic":  "academic",
	"history":   "history",
	"classic":   "classic",
	"modern":    "modern",
	"minimal":   "modern",
}

func normalizePublicationProfile(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if profile, ok := publicationProfiles[name]; ok {
		return profile
	}
	return ""
}

func isPublicationProfile(name string) bool {
	return normalizePublicationProfile(name) != ""
}
