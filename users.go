package main

import (
	"bufio"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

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

func (u *UserStore) LoadIfChanged() error {
	info, err := os.Stat(u.path)
	if err != nil {
		if os.IsNotExist(err) {
			u.mu.Lock()
			u.users = make(map[string]struct{})
			u.modTime = time.Time{}
			u.mu.Unlock()
			return nil
		}
		return err
	}

	if info.ModTime().Equal(u.modTime) {
		return nil
	}

	file, err := os.Open(u.path)
	if err != nil {
		return err
	}
	defer file.Close()

	newUsers := make(map[string]struct{})
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		newUsers[line] = struct{}{}
	}

	if err := scanner.Err(); err != nil {
		return err
	}

	u.mu.Lock()
	u.users = newUsers
	u.modTime = info.ModTime()
	u.mu.Unlock()

	log.Printf("reloaded users.txt (%d users)", len(newUsers))
	return nil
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
