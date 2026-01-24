package users

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUserStoreLoadsUsers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "users.txt")
	content := []byte(`
UserOne
# comment

userTwo
; another comment
`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatalf("write users file: %v", err)
	}

	store := NewUserStore(path)
	changed, err := store.LoadIfChanged()
	if err != nil {
		t.Fatalf("load users: %v", err)
	}
	if !changed {
		t.Fatalf("expected LoadIfChanged to report changes")
	}

	got := store.Users()
	seen := make(map[string]struct{}, len(got))
	for _, user := range got {
		seen[user] = struct{}{}
	}

	if _, ok := seen["userone"]; !ok {
		t.Fatalf("expected userone to be loaded")
	}
	if _, ok := seen["usertwo"]; !ok {
		t.Fatalf("expected usertwo to be loaded")
	}
}

func TestUserStoreClearsWhenMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "users.txt")
	if err := os.WriteFile(path, []byte("someone\n"), 0o600); err != nil {
		t.Fatalf("write users file: %v", err)
	}

	store := NewUserStore(path)
	if _, err := store.LoadIfChanged(); err != nil {
		t.Fatalf("load users: %v", err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatalf("remove users file: %v", err)
	}

	changed, err := store.LoadIfChanged()
	if err != nil {
		t.Fatalf("reload after delete: %v", err)
	}
	if !changed {
		t.Fatalf("expected LoadIfChanged to report changes after delete")
	}
	if len(store.Users()) != 0 {
		t.Fatalf("expected users to be cleared after delete")
	}
}
