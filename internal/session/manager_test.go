package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewSessionCreatesFreshWorkspaceAndCleansPreviousSession(t *testing.T) {
	root := t.TempDir()
	manager, err := NewManager(root)
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}

	first, err := manager.Start()
	if err != nil {
		t.Fatalf("first Start() error = %v", err)
	}
	oldFile := filepath.Join(first.Workspace, "left-behind.py")
	if err := os.WriteFile(oldFile, []byte("print('old')"), 0o600); err != nil {
		t.Fatalf("write old session file: %v", err)
	}

	if err := manager.End(); err != nil {
		t.Fatalf("End() error = %v", err)
	}
	if _, err := os.Stat(first.Workspace); !os.IsNotExist(err) {
		t.Fatalf("old workspace still exists after End(): %v", err)
	}

	second, err := manager.Start()
	if err != nil {
		t.Fatalf("second Start() error = %v", err)
	}
	if second.ID == first.ID {
		t.Fatalf("new session reused ID %q", first.ID)
	}
	entries, err := os.ReadDir(second.Workspace)
	if err != nil {
		t.Fatalf("read new workspace: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("new workspace is not empty: %v", entries)
	}
	if !strings.HasPrefix(filepath.Base(second.Workspace), sessionPrefix) {
		t.Fatalf("workspace %q does not use session prefix", second.Workspace)
	}
}

func TestCleanupStaleRemovesOnlySessionDirectories(t *testing.T) {
	root := t.TempDir()
	stale := filepath.Join(root, sessionPrefix+"stale")
	unrelated := filepath.Join(root, "teacher-notes")
	if err := os.MkdirAll(stale, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(unrelated, 0o700); err != nil {
		t.Fatal(err)
	}

	manager, err := NewManager(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.CleanupStale(); err != nil {
		t.Fatalf("CleanupStale() error = %v", err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("stale session still exists: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated directory was removed: %v", err)
	}
}
