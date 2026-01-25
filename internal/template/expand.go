// Template token expansion logic.
package template

import (
	"fmt"
	"strings"
	"time"

	"twitch-recorder/internal/twitch"
)

// TemplateContext supplies metadata used by template tokens.
type TemplateContext struct {
	User       twitch.TwitchUser
	Stream     twitch.TwitchStream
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
