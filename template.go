// Template expansion, sanitization, and filename helpers for recorder output paths.
package main

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	defaultTimeFormat      = "20060102-150405"
	maxTemplateValueLength = 100
)

type TemplateContext struct {
	User       TwitchUser
	Stream     TwitchStream
	RecordedAt time.Time
	Quality    string
}

// ExpandFilenameTemplate resolves {token} placeholders with {{ and }} escapes.
func ExpandFilenameTemplate(template string, ctx TemplateContext) (string, error) {
	if strings.TrimSpace(template) == "" {
		return "", fmt.Errorf("template is empty")
	}

	var out strings.Builder
	out.Grow(len(template))

	for i := 0; i < len(template); {
		switch template[i] {
		case '{':
			if i+1 < len(template) && template[i+1] == '{' {
				out.WriteByte('{')
				i += 2
				continue
			}
			end := strings.IndexByte(template[i+1:], '}')
			if end == -1 {
				return "", fmt.Errorf("unterminated template token")
			}
			token := strings.TrimSpace(template[i+1 : i+1+end])
			if token == "" {
				return "", fmt.Errorf("empty template token")
			}
			value, err := resolveTemplateToken(token, ctx)
			if err != nil {
				return "", err
			}
			out.WriteString(value)
			i += end + 2
		case '}':
			if i+1 < len(template) && template[i+1] == '}' {
				out.WriteByte('}')
				i += 2
				continue
			}
			return "", fmt.Errorf("unexpected } in template")
		default:
			out.WriteByte(template[i])
			i++
		}
	}

	return out.String(), nil
}

func resolveTemplateToken(token string, ctx TemplateContext) (string, error) {
	name, format := splitTemplateToken(token)

	switch name {
	case "user", "login", "user_login", "channel", "streamer":
		return sanitizeFilenameValue(ctx.User.Login), nil
	case "user_id", "id", "channel_id", "streamer_id":
		return sanitizeFilenameValue(ctx.User.ID), nil
	case "user_name", "display_name":
		displayName := ctx.User.DisplayName
		if displayName == "" {
			displayName = ctx.User.Login
		}
		return sanitizeFilenameValue(displayName), nil
	case "stream_id":
		return sanitizeFilenameValue(ctx.Stream.ID), nil
	case "title", "stream_title":
		return sanitizeFilenameValue(ctx.Stream.Title), nil
	case "game", "category", "game_name", "category_name":
		return sanitizeFilenameValue(ctx.Stream.GameName), nil
	case "game_id":
		return sanitizeFilenameValue(ctx.Stream.GameID), nil
	case "started_at", "stream_started_at":
		value, err := formatTemplateTime(ctx.Stream.StartedAt, format)
		if err != nil {
			return "", err
		}
		return sanitizeFilenameValue(value), nil
	case "time", "recorded_at":
		value, err := formatTemplateTime(ctx.RecordedAt, format)
		if err != nil {
			return "", err
		}
		return sanitizeFilenameValue(value), nil
	case "quality":
		return sanitizeFilenameValue(ctx.Quality), nil
	default:
		return "", fmt.Errorf("unknown template token %q", name)
	}
}

func splitTemplateToken(token string) (string, string) {
	parts := strings.SplitN(token, ":", 2)
	name := strings.ToLower(strings.TrimSpace(parts[0]))
	if len(parts) == 1 {
		return name, ""
	}
	return name, strings.TrimSpace(parts[1])
}

func formatTemplateTime(value time.Time, format string) (string, error) {
	if value.IsZero() {
		return "", nil
	}
	if format == "" {
		format = defaultTimeFormat
	}
	value = value.In(time.Local)
	if strings.Contains(format, "%") {
		return formatStrftime(value, format)
	}
	return value.Format(format), nil
}

func formatStrftime(value time.Time, format string) (string, error) {
	var out strings.Builder
	out.Grow(len(format))

	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			out.WriteByte(format[i])
			continue
		}
		if i+1 >= len(format) {
			return "", fmt.Errorf("dangling %% in time format")
		}
		i++
		switch format[i] {
		case '%':
			out.WriteByte('%')
		case 'Y':
			out.WriteString(value.Format("2006"))
		case 'y':
			out.WriteString(value.Format("06"))
		case 'm':
			out.WriteString(value.Format("01"))
		case 'd':
			out.WriteString(value.Format("02"))
		case 'H':
			out.WriteString(value.Format("15"))
		case 'I':
			out.WriteString(value.Format("03"))
		case 'M':
			out.WriteString(value.Format("04"))
		case 'S':
			out.WriteString(value.Format("05"))
		case 'f':
			out.WriteString(fmt.Sprintf("%06d", value.Nanosecond()/1000))
		case 'L':
			out.WriteString(fmt.Sprintf("%03d", value.Nanosecond()/1e6))
		case 'z':
			out.WriteString(value.Format("-0700"))
		case 'Z':
			out.WriteString(value.Format("MST"))
		case 'a':
			out.WriteString(value.Format("Mon"))
		case 'A':
			out.WriteString(value.Format("Monday"))
		case 'b':
			out.WriteString(value.Format("Jan"))
		case 'B':
			out.WriteString(value.Format("January"))
		case 'j':
			out.WriteString(value.Format("002"))
		case 'p':
			out.WriteString(value.Format("PM"))
		case 's':
			out.WriteString(strconv.FormatInt(value.Unix(), 10))
		case 'T':
			out.WriteString(value.Format("15:04:05"))
		case 'F':
			out.WriteString(value.Format("2006-01-02"))
		case 'R':
			out.WriteString(value.Format("15:04"))
		case 'D':
			out.WriteString(value.Format("01/02/06"))
		default:
			return "", fmt.Errorf("unsupported strftime directive %%%c", format[i])
		}
	}

	return out.String(), nil
}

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

func ensureExtension(path, ext string) string {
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
