package session

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const sessionPrefix = "ai-python-session-"

type Session struct {
	ID        string
	Workspace string
	StartedAt time.Time
}

type Manager struct {
	root    string
	mu      sync.Mutex
	current *Session
}

func NewManager(root string) (*Manager, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	return &Manager{root: root}, nil
}

func (m *Manager) Start() (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.current != nil {
		if err := os.RemoveAll(m.current.Workspace); err != nil {
			return nil, err
		}
		m.current = nil
	}

	workspace, err := os.MkdirTemp(m.root, sessionPrefix)
	if err != nil {
		return nil, err
	}
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		_ = os.RemoveAll(workspace)
		return nil, err
	}
	current := &Session{
		ID:        hex.EncodeToString(id),
		Workspace: workspace,
		StartedAt: time.Now(),
	}
	m.current = current
	return current, nil
}

func (m *Manager) Current() *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current == nil {
		return nil
	}
	copy := *m.current
	return &copy
}

func (m *Manager) End() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.current == nil {
		return nil
	}
	workspace := m.current.Workspace
	m.current = nil
	return os.RemoveAll(workspace)
}

func (m *Manager) Root() string {
	return m.root
}

func (m *Manager) CleanupStale() error {
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() && len(entry.Name()) >= len(sessionPrefix) &&
			entry.Name()[:len(sessionPrefix)] == sessionPrefix {
			if err := os.RemoveAll(filepath.Join(m.root, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
