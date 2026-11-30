package storage

import (
	"fmt"
	"sort"

	"keel/server/internal/config"
)

type Manager struct {
	providers map[string]Provider
	defaultID string
}

func NewManager(cfg config.StorageConfig) (*Manager, error) {
	local, err := NewLocal(cfg.LocalRoot)
	if err != nil {
		return nil, fmt.Errorf("create local storage: %w", err)
	}
	manager := &Manager{providers: map[string]Provider{"local": local}, defaultID: cfg.DefaultProvider}
	if cfg.Qiniu.AccessKey != "" || cfg.Qiniu.SecretKey != "" || cfg.Qiniu.Bucket != "" {
		provider, err := NewQiniu(cfg.Qiniu)
		if err != nil {
			return nil, err
		}
		manager.providers["qiniu"] = provider
	}
	if cfg.COS.SecretID != "" || cfg.COS.SecretKey != "" || cfg.COS.Bucket != "" {
		provider, err := NewCOS(cfg.COS)
		if err != nil {
			return nil, err
		}
		manager.providers["cos"] = provider
	}
	if _, ok := manager.providers[manager.defaultID]; !ok {
		return nil, fmt.Errorf("default storage provider %q is not configured", manager.defaultID)
	}
	return manager, nil
}

func (m *Manager) Default() Provider { return m.providers[m.defaultID] }

func (m *Manager) Get(name string) (Provider, bool) {
	provider, ok := m.providers[name]
	return provider, ok
}

func (m *Manager) Names() []string {
	names := make([]string, 0, len(m.providers))
	for name := range m.providers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
