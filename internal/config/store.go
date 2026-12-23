package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type RegisteredModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type Settings struct {
	Provider        string            `json:"provider"`
	Endpoint        string            `json:"endpoint"`
	RemoteModel     string            `json:"remoteModel"`
	DefaultModelID  string            `json:"defaultModelID"`
	AutoLoadModelID string            `json:"autoLoadModelID"`
	Models          []RegisteredModel `json:"models"`
	ContextSize     int               `json:"contextSize"`
	Threads         int               `json:"threads"`
}

type Store struct {
	Path string
}

func (s *Store) Save(settings Settings) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.Path, data, 0o600)
}

func (s *Store) Load() (Settings, error) {
	data, err := os.ReadFile(s.Path)
	if os.IsNotExist(err) {
		return DefaultSettings(), nil
	}
	if err != nil {
		return Settings{}, err
	}
	var settings Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		return Settings{}, err
	}
	return settings, nil
}

func DefaultSettings() Settings {
	return Settings{
		Provider:    "mock",
		ContextSize: 4096,
		Threads:     0,
	}
}
