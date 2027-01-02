package pdfstyle

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// ValidateEmbeddedCSS rejects markup-breaking CSS and references to external resources.
func ValidateEmbeddedCSS(css []byte) error {
	lower := strings.ToLower(string(css))
	if strings.Contains(lower, "</style") {
		return fmt.Errorf("CSS must not contain a closing style element")
	}
	for i := 0; i < len(css); {
		if css[i] == '/' && i+1 < len(css) && css[i+1] == '*' {
			if end := cssCommentEnd(css, i+2); end >= 0 {
				i = end
				continue
			}
			return fmt.Errorf("unterminated CSS comment")
		}
		if css[i] == '\'' || css[i] == '"' {
			end, ok := cssStringEnd(css, i)
			if !ok {
				return fmt.Errorf("unterminated CSS string")
			}
			i = end
			continue
		}
		if hasCSSIdentifier(css, i, "@import") {
			return fmt.Errorf("@import is not allowed; combine stylesheets into project-local CSS")
		}
		if hasCSSIdentifier(css, i, "url(") {
			end, value, ok := cssURLAt(css, i)
			if !ok {
				return fmt.Errorf("malformed CSS url() resource")
			}
			if err := validateCSSResource(value); err != nil {
				return err
			}
			i = end
			continue
		}
		i++
	}
	return nil
}

// EmbedCSSResources validates CSS and embeds local url() resources as data URLs.
// Resources must resolve inside root, including through symlinks.
func EmbedCSSResources(root, base string, css []byte) ([]byte, error) {
	if err := ValidateEmbeddedCSS(css); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	last := 0
	for i := 0; i < len(css); {
		if css[i] == '/' && i+1 < len(css) && css[i+1] == '*' {
			end := cssCommentEnd(css, i+2)
			if end < 0 {
				return nil, fmt.Errorf("unterminated CSS comment")
			}
			i = end
			continue
		}
		if css[i] == '\'' || css[i] == '"' {
			end, ok := cssStringEnd(css, i)
			if !ok {
				return nil, fmt.Errorf("unterminated CSS string")
			}
			i = end
			continue
		}
		if !hasCSSIdentifier(css, i, "url(") {
			i++
			continue
		}
		end, value, ok := cssURLAt(css, i)
		if !ok {
			return nil, fmt.Errorf("malformed CSS url() resource")
		}
		if strings.HasPrefix(value, "#") || strings.HasPrefix(value, "data:font/ttf;base64,") || strings.HasPrefix(value, "data:font/otf;base64,") || strings.HasPrefix(value, "data:font/woff2;base64,") {
			i = end
			continue
		}
		parsed, err := url.Parse(value)
		if err != nil {
			return nil, fmt.Errorf("invalid CSS resource %q: %w", value, err)
		}
		name, err := url.PathUnescape(parsed.Path)
		if err != nil {
			return nil, fmt.Errorf("invalid CSS resource path %q: %w", value, err)
		}
		path := filepath.Clean(filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(name, `\`, "/"))))
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return nil, err
		}
		path, err = ResolveWithinRoot(root, filepath.ToSlash(relative))
		if err != nil {
			return nil, fmt.Errorf("CSS resource %q: %w", value, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("missing CSS resource %q: %w", value, err)
		}
		mediaType := mime.TypeByExtension(filepath.Ext(path))
		if mediaType == "" {
			mediaType = "application/octet-stream"
		}
		out.Write(css[last:i])
		fmt.Fprintf(&out, "url(data:%s;base64,%s)", mediaType, base64.StdEncoding.EncodeToString(data))
		last = end
		i = end
	}
	out.Write(css[last:])
	return out.Bytes(), nil
}

// ResolveWithinRoot resolves a relative resource path and rejects traversal or symlink escapes.
func ResolveWithinRoot(root, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", errors.New("path must not be empty")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve resource root: %w", err)
	}
	portableName := strings.ReplaceAll(name, `\`, "/")
	clean := filepath.Clean(filepath.FromSlash(portableName))
	if filepath.IsAbs(clean) || (len(portableName) >= 3 && isASCIIAlpha(portableName[0]) && portableName[1] == ':' && portableName[2] == '/') {
		return "", fmt.Errorf("absolute paths are not allowed: %s", name)
	}
	full := filepath.Join(absRoot, clean)
	rel, err := filepath.Rel(absRoot, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes the resource root: %s", name)
	}
	if err := verifyWithinRoot(absRoot, full); err != nil {
		return "", fmt.Errorf("path %q: %w", name, err)
	}
	return full, nil
}

func verifyWithinRoot(root, path string) error {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("resolve resource root: %w", err)
	}
	probe := path
	for {
		resolved, resolveErr := filepath.EvalSymlinks(probe)
		if resolveErr == nil {
			if !pathWithinRoot(resolvedRoot, resolved) {
				return errors.New("path resolves outside the resource root through a symbolic link")
			}
			return nil
		}
		if !errors.Is(resolveErr, os.ErrNotExist) {
			return resolveErr
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return nil
		}
		probe = parent
	}
}

func pathWithinRoot(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isASCIIAlpha(value byte) bool {
	return (value >= 'A' && value <= 'Z') || (value >= 'a' && value <= 'z')
}

func cssCommentEnd(css []byte, start int) int {
	for i := start; i+1 < len(css); i++ {
		if css[i] == '*' && css[i+1] == '/' {
			return i + 2
		}
	}
	return -1
}

func cssStringEnd(css []byte, start int) (int, bool) {
	quote := css[start]
	escaped := false
	for i := start + 1; i < len(css); i++ {
		if escaped {
			escaped = false
			continue
		}
		if css[i] == '\\' {
			escaped = true
			continue
		}
		if css[i] == quote {
			return i + 1, true
		}
	}
	return start, false
}

func hasCSSIdentifier(css []byte, start int, ident string) bool {
	if start+len(ident) > len(css) || !strings.EqualFold(string(css[start:start+len(ident)]), ident) {
		return false
	}
	if start > 0 {
		previous := css[start-1]
		if (previous >= 'a' && previous <= 'z') || (previous >= 'A' && previous <= 'Z') || (previous >= '0' && previous <= '9') || previous == '-' || previous == '_' {
			return false
		}
	}
	return true
}

func cssURLAt(css []byte, start int) (int, string, bool) {
	i := start + len("url(")
	for i < len(css) {
		if css[i] == '\'' || css[i] == '"' {
			end, ok := cssStringEnd(css, i)
			if !ok {
				return start, "", false
			}
			i = end
			continue
		}
		if css[i] == ')' {
			value := strings.TrimSpace(string(css[start+len("url(") : i]))
			if len(value) >= 2 && ((value[0] == '\'' && value[len(value)-1] == '\'') || (value[0] == '"' && value[len(value)-1] == '"')) {
				value = value[1 : len(value)-1]
			}
			return i + 1, strings.TrimSpace(value), true
		}
		i++
	}
	return start, "", false
}

func validateCSSResource(value string) error {
	if value == "" {
		return fmt.Errorf("CSS url() resource must not be empty")
	}
	if strings.HasPrefix(value, "data:image/") || strings.HasPrefix(value, "data:application/octet-stream;") {
		return nil
	}
	if strings.HasPrefix(value, "#") || strings.HasPrefix(value, "data:font/ttf;base64,") || strings.HasPrefix(value, "data:font/otf;base64,") || strings.HasPrefix(value, "data:font/woff2;base64,") {
		return nil
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("invalid CSS resource %q: %w", value, err)
	}
	if parsed.Scheme != "" || strings.HasPrefix(value, "//") {
		return fmt.Errorf("external CSS resource is not allowed: %s", value)
	}
	return nil
}
