package model

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverGGUFFindsLocalModelFilesWithoutCopyingThem(t *testing.T) {
	root := t.TempDir()
	modelPath := filepath.Join(root, "qwen-small-q4.gguf")
	if err := os.WriteFile(modelPath, []byte("gguf-test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("ignore"), 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "another-folder")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	nestedModel := filepath.Join(nested, "second.GGUF")
	if err := os.WriteFile(nestedModel, []byte("gguf-second"), 0o600); err != nil {
		t.Fatal(err)
	}

	found, err := DiscoverGGUF(root)
	if err != nil {
		t.Fatalf("DiscoverGGUF() error = %v", err)
	}
	if len(found) != 2 {
		t.Fatalf("found %d models: %#v", len(found), found)
	}
	expected := map[string]bool{modelPath: true, nestedModel: true}
	for _, item := range found {
		if item.Name == "" || item.Path == "" || item.Size <= 0 {
			t.Fatalf("incomplete model entry: %#v", item)
		}
		if !expected[item.Path] {
			t.Fatalf("unexpected scan path: %#v", item)
		}
	}
}

func TestDiscoverGGUFContinuesPastInaccessibleNestedFolder(t *testing.T) {
	root := t.TempDir()
	modelPath := filepath.Join(root, "a-model.gguf")
	if err := os.WriteFile(modelPath, []byte("gguf-test"), 0o600); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(root, "locked")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Skipf("cannot make inaccessible test directory: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	found, err := DiscoverGGUF(root)
	if err != nil {
		t.Fatalf("DiscoverGGUF() stopped at inaccessible nested folder: %v", err)
	}
	if len(found) != 1 || found[0].Path != modelPath {
		t.Fatalf("found = %#v", found)
	}
}
