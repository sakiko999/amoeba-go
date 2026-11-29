// 订阅实体的本地 JSON 持久化与并发安全读写。

package subscriptions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type store struct {
	mu    sync.RWMutex
	path  string
	items []Entity
}

func newStore(path string) (*store, error) {
	s := &store{path: path, items: []Entity{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *store) load() error {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var list []Entity
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	filtered := make([]Entity, 0, len(list))
	seen := make(map[string]bool, len(list))
	for _, item := range list {
		if strings.TrimSpace(item.Key) == "" || seen[item.Key] {
			continue
		}
		seen[item.Key] = true
		filtered = append(filtered, item)
	}
	s.items = filtered
	return nil
}

func (s *store) list() []Entity {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Entity, len(s.items))
	copy(out, s.items)
	return out
}

func (s *store) get(key string) (Entity, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, item := range s.items {
		if item.Key == key {
			return item, true
		}
	}
	return Entity{}, false
}

func (s *store) upsert(entity Entity, nowMs int64) (Entity, []Entity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, cur := range s.items {
		if sameEntity(cur, entity) {
			idx = i
			break
		}
	}
	var saved Entity
	if idx >= 0 {
		saved = mergeSubscribed(s.items[idx], entity)
		s.items[idx] = saved
	} else {
		if entity.AddedAt == 0 {
			entity.AddedAt = nowMs
		}
		saved = entity
		// 新订阅排到最前面
		s.items = append([]Entity{saved}, s.items...)
	}
	if err := s.persistLocked(); err != nil {
		return Entity{}, nil, err
	}
	snapshot := make([]Entity, len(s.items))
	copy(snapshot, s.items)
	return saved, snapshot, nil
}

func (s *store) remove(key string) (bool, []Entity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, cur := range s.items {
		if cur.Key == key {
			idx = i
			break
		}
	}
	if idx < 0 {
		snapshot := make([]Entity, len(s.items))
		copy(snapshot, s.items)
		return false, snapshot, nil
	}
	s.items = append(s.items[:idx], s.items[idx+1:]...)
	if err := s.persistLocked(); err != nil {
		return false, nil, err
	}
	snapshot := make([]Entity, len(s.items))
	copy(snapshot, s.items)
	return true, snapshot, nil
}

func (s *store) applyUpdates(updates map[string]Entity) ([]Entity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, cur := range s.items {
		if next, ok := updates[cur.Key]; ok {
			next.AddedAt = cur.AddedAt
			s.items[i] = next
		}
	}
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	snapshot := make([]Entity, len(s.items))
	copy(snapshot, s.items)
	return snapshot, nil
}

func (s *store) persistLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.items, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(s.path, data, 0o600)
	}
	return nil
}
