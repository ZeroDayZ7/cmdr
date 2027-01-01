package system

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

const IgnoreFileName = ".cmdr-system.ignore"

var defaultTechnicalExclusions = []string{
	"System Volume Information",
	"$Recycle.Bin",
	"pagefile.sys",
	"swapfile.sys",
	"hiberfil.sys",
	"Thumbs.db",
}

type exclusionRule struct {
	pattern       string
	directoryOnly bool
	baseOnly      bool
	absolute      bool
}

// Exclusions combines built-in technical rules, a global/user ignore file,
// an explicitly selected ignore file, and CLI --exclude values.
type Exclusions struct {
	root  string
	rules []exclusionRule
}

func NewExclusions(root string) *Exclusions {
	m := &Exclusions{root: filepath.Clean(root)}
	for _, pattern := range defaultTechnicalExclusions {
		m.rules = append(m.rules, parseRule(pattern))
	}
	return m
}

func (m *Exclusions) AddPattern(pattern string) {
	pattern = strings.TrimSpace(pattern)
	if pattern != "" {
		m.rules = append(m.rules, parseRule(pattern))
	}
}

func (m *Exclusions) AddLines(lines []string) {
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		m.AddPattern(line)
	}
}

func (m *Exclusions) LoadFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	m.AddLines(lines)
	return nil
}

func parseRule(raw string) exclusionRule {
	raw = strings.TrimSpace(raw)
	directoryOnly := strings.HasSuffix(raw, "/")
	if directoryOnly {
		raw = strings.TrimSuffix(raw, "/")
	}

	rootRelative := strings.HasPrefix(raw, "/")
	if rootRelative {
		raw = strings.TrimPrefix(raw, "/")
	}

	normalizedForOS := strings.ReplaceAll(raw, "\\", "/")
	normalizedForOS = strings.ReplaceAll(normalizedForOS, "/", string(filepath.Separator))
	absolute := !rootRelative && filepath.IsAbs(normalizedForOS)

	pattern := strings.ReplaceAll(raw, "\\", "/")
	baseOnly := !strings.Contains(pattern, "/")
	return exclusionRule{pattern: pattern, directoryOnly: directoryOnly, baseOnly: baseOnly, absolute: absolute}
}

func (m *Exclusions) Match(path string, isDir bool) bool {
	cleanPath := filepath.Clean(path)
	rel, err := filepath.Rel(m.root, cleanPath)
	if err != nil {
		rel = cleanPath
	}
	rel = filepath.ToSlash(rel)
	name := filepath.Base(cleanPath)

	for _, rule := range m.rules {
		if rule.directoryOnly && !isDir {
			continue
		}

		if rule.absolute {
			absolutePattern := filepath.Clean(strings.ReplaceAll(rule.pattern, "/", string(filepath.Separator)))
			matchesPath := cleanPath == absolutePattern
			if runtime.GOOS == "windows" {
				matchesPath = strings.EqualFold(cleanPath, absolutePattern)
			}
			if matchesPath {
				return true
			}
			if isDir {
				candidatePrefix := cleanPath + string(filepath.Separator)
				patternPrefix := absolutePattern + string(filepath.Separator)
				if strings.HasPrefix(candidatePrefix, patternPrefix) {
					return true
				}
				if runtime.GOOS == "windows" && strings.HasPrefix(strings.ToLower(candidatePrefix), strings.ToLower(patternPrefix)) {
					return true
				}
			}
			continue
		}

		if rule.baseOnly {
			if globMatch(rule.pattern, name) {
				return true
			}
			continue
		}

		pattern := strings.TrimPrefix(rule.pattern, "/")
		if globMatch(pattern, rel) {
			return true
		}
	}
	return false
}

func globMatch(pattern, text string) bool {
	pattern = strings.TrimPrefix(filepath.ToSlash(pattern), "./")
	text = filepath.ToSlash(text)

	patternSegments := strings.Split(pattern, "/")
	textSegments := strings.Split(text, "/")
	if pattern == "" {
		return text == ""
	}

	var matchSegments func(int, int) bool
	matchSegments = func(patternIndex, textIndex int) bool {
		if patternIndex == len(patternSegments) {
			return textIndex == len(textSegments)
		}
		segment := patternSegments[patternIndex]
		if segment == "**" {
			if matchSegments(patternIndex+1, textIndex) {
				return true
			}
			return textIndex < len(textSegments) && matchSegments(patternIndex, textIndex+1)
		}
		if textIndex >= len(textSegments) {
			return false
		}
		patternSegment := segment
		textSegment := textSegments[textIndex]
		if runtime.GOOS == "windows" {
			patternSegment = strings.ToLower(patternSegment)
			textSegment = strings.ToLower(textSegment)
		}
		matched, err := path.Match(patternSegment, textSegment)
		return err == nil && matched && matchSegments(patternIndex+1, textIndex+1)
	}
	return matchSegments(0, 0)
}

func DefaultIgnoreContent() string {
	return strings.Join([]string{
		"# cmdr system scan exclusions",
		"# This file is user-controlled and is not populated with broad exclusions automatically.",
		"# Examples (remove the leading # to enable a rule):",
		"# node_modules/",
		"# .git/",
		"# target/",
		"# vendor/",
		"# dist/",
		"# build/",
		"# *.tmp",
		"",
	}, "\n")
}
