# Filename Templates

The `streamlink_output_template` setting controls output filenames. The recorder expands the template itself (not Streamlink) and then forces a `.ts` extension so partial recordings stay playable. Relative templates are joined under `record_dir` (and the per-user subdirectory if enabled). If template expansion fails (unknown token, unsupported time format, etc.), the recorder logs a warning and falls back to the default template.

## Tokens

You can use the following tokens in `streamlink_output_template`:

- `{user}` / `{login}` / `{user_login}` / `{channel}` / `{streamer}`: Twitch login (lowercase).
- `{user_id}` / `{id}` / `{channel_id}` / `{streamer_id}`: Twitch user ID.
- `{user_name}` / `{display_name}`: Twitch display name.
- `{stream_id}`: Twitch stream ID.
- `{title}` / `{stream_title}`: Stream title.
- `{game}` / `{category}` / `{game_name}` / `{category_name}`: Game/category name.
- `{game_id}`: Game/category ID.
- `{started_at}` / `{stream_started_at}`: Stream start time.
- `{time}` / `{recorded_at}`: Recording start time.
- `{quality}`: Streamlink quality string.

Token values are sanitized for filesystem safety (invalid characters replaced with `-`, whitespace collapsed, Windows-reserved names prefixed, and values truncated to 100 characters).

## Time Formatting

Use `{time:FORMAT}` or `{started_at:FORMAT}` to control time formatting.

- If `FORMAT` contains `%`, a strftime-like parser is used.
- Otherwise, Go time layout strings are used.
- If omitted, the default format is `20060102-150405`.
- Times are formatted in the server's local timezone.

Supported `strftime` directives:

`%Y` `%y` `%m` `%d` `%H` `%I` `%M` `%S` `%f` `%L` `%z` `%Z` `%a` `%A` `%b` `%B` `%j` `%p` `%s` `%T` `%F` `%R` `%D` `%%`

## Escaping

Use `{{` and `}}` to render literal `{` or `}` characters.

### Examples:

```
streamlink_output_template={user}-{time:%Y%m%d%H%M%S}
```

```
streamlink_output_template={user}/{game}-{title}-{started_at:%Y%m%d}
```

If `record_subdir_per_user=true`, templates that include `{user}/...` will create a nested user directory.

## Troubleshooting

If template expansion fails, the recorder logs a warning and falls back to the default template.

Some common causes include:

- Unknown tokens (for example, `{streamid}` instead of `{stream_id}`).
- Unsupported `strftime` directives (only the listed `%` codes are supported).
- Templates that become empty after sanitization (for example, a title made of only invalid characters).

Sanitization also replaces invalid filename characters with `-`, collapses whitespace, trims trailing punctuation, and prefixes Windows-reserved names with `_`.
