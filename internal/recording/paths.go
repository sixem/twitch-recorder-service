// Home directory expansion for config paths.
package recording

import (
	"os"
	"path/filepath"
	"strings"
)

// expandHome resolves ~ and ~/ prefixes to the user's home directory.
func expandHome(path string) string {
	if path == "" {
		return path
	}
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return home
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[2:])
	}
	return path
}
