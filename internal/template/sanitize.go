// Filename sanitization helpers for template expansion.
package template

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxTemplateValueLength = 100

func sanitizeFilenameValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	// Collapse whitespace and replace invalid characters to keep filenames portable.
	var out strings.Builder
	out.Grow(len(value))

	replaced := false
	for _, r := range value {
		if r == 0 || r < 32 || r == 127 {
			continue
		}
		if isInvalidFilenameRune(r) || unicode.IsSpace(r) {
			if !replaced {
				out.WriteByte('-')
				replaced = true
			}
			continue
		}
		out.WriteRune(r)
		replaced = false
	}

	result := strings.Trim(out.String(), " .-_")
	if isWindowsReservedName(result) {
		result = "_" + result
	}
	result = trimRunes(result, maxTemplateValueLength)
	return result
}

func isInvalidFilenameRune(r rune) bool {
	switch r {
	case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
		return true
	default:
		return false
	}
}

func trimRunes(value string, max int) string {
	if max <= 0 || value == "" {
		return value
	}
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	count := 0
	for idx := range value {
		if count == max {
			return value[:idx]
		}
		count++
	}
	return value
}

// EnsureExtension replaces the existing file extension with ext.
func EnsureExtension(path, ext string) string {
	if path == "" {
		return path
	}
	if ext == "" {
		return path
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}

	// Strip any existing extension and re-add the requested one, while keeping
	// Windows-reserved names from becoming invalid filenames.
	base := strings.TrimSuffix(path, filepath.Ext(path))
	baseName := filepath.Base(base)
	if isWindowsReservedName(baseName) {
		base = filepath.Join(filepath.Dir(base), "_"+baseName)
	}
	return base + ext
}

func isWindowsReservedName(name string) bool {
	if name == "" {
		return false
	}
	switch strings.ToLower(name) {
	case "con", "prn", "aux", "nul",
		"com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
		"lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9":
		return true
	default:
		return false
	}
}
