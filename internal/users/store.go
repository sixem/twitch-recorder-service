// User list storage and reload detection.
package users

import (
	"bufio"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// UserStore tracks the user list file and reloads when it changes.
type UserStore struct {
	path    string
	users   map[string]struct{}
	modTime time.Time
	mu      sync.RWMutex
}

func NewUserStore(path string) *UserStore {
	return &UserStore{
		path:  path,
		users: make(map[string]struct{}),
	}
}

func (u *UserStore) LoadIfChanged() (bool, error) {
	info, err := os.Stat(u.path)
	if err != nil {
		if os.IsNotExist(err) {
			u.mu.RLock()
			wasEmpty := len(u.users) == 0
			prevMod := u.modTime
			u.mu.RUnlock()

			if wasEmpty && prevMod.IsZero() {
				return false, nil
			}

			u.mu.Lock()
			u.users = make(map[string]struct{})
			u.modTime = time.Time{}
			u.mu.Unlock()
			return true, nil
		}
		return false, err
	}

	if info.ModTime().Equal(u.modTime) {
		return false, nil
	}

	file, err := os.Open(u.path)
	if err != nil {
		return false, err
	}
	defer file.Close()

	newUsers := make(map[string]struct{})
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		line = strings.ToLower(line)
		newUsers[line] = struct{}{}
	}

	if err := scanner.Err(); err != nil {
		return false, err
	}

	u.mu.Lock()
	u.users = newUsers
	u.modTime = info.ModTime()
	u.mu.Unlock()

	log.Printf("reloaded users.txt (%d users)", len(newUsers))
	return true, nil
}

func (u *UserStore) Users() []string {
	u.mu.RLock()
	defer u.mu.RUnlock()

	out := make([]string, 0, len(u.users))
	for user := range u.users {
		out = append(out, user)
	}
	return out
}
