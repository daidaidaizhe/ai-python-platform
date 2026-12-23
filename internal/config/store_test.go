package config

import (
	"path/filepath"
	"testing"
)

func TestStorePersistsTeacherModelConfiguration(t *testing.T) {
	store := &Store{Path: filepath.Join(t.TempDir(), "config.json")}
	want := Settings{
		Provider:       "compatible",
		Endpoint:       "http://127.0.0.1:1234/v1",
		RemoteModel:    "qwen-local",
		DefaultModelID: "model-1",
		Models: []RegisteredModel{{
			ID:   "model-1",
			Name: "课堂模型",
			Path: `D:\AI\Models\qwen.gguf`,
			Size: 1_234_567,
		}},
		ContextSize: 4096,
		Threads:     4,
	}
	if err := store.Save(want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Provider != want.Provider || got.DefaultModelID != "model-1" {
		t.Fatalf("loaded settings = %#v", got)
	}
	if len(got.Models) != 1 || got.Models[0].Path != want.Models[0].Path {
		t.Fatalf("loaded models = %#v", got.Models)
	}
}

func TestStoreUsesClassroomDefaultsWhenNoConfigurationExists(t *testing.T) {
	store := &Store{Path: filepath.Join(t.TempDir(), "missing.json")}
	settings, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if settings.Provider != "mock" || settings.ContextSize != 4096 {
		t.Fatalf("defaults = %#v", settings)
	}
}
