// 订阅实体的统一 SQLite 持久化与并发安全读写（读写 storage.db 的 subscriptions 表）。

package subscriptions

import (
	"context"
	"strings"
	"sync"

	"mygo-host/platform"
)

type store struct {
	mu    sync.RWMutex
	db    platform.SQLStore
	items []Entity
}

func newStore(db platform.SQLStore) (*store, error) {
	s := &store{db: db, items: []Entity{}}
	if db != nil {
		if err := s.load(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *store) load() error {
	rows, err := s.db.Query(
		context.Background(),
		`SELECT key, platform, name, avatar, room_id, uid, url, summary,
		        live_title, live_status, live_online, live_cover, is_record,
		        show_time, added_at, checked_at, last_error
		 FROM subscriptions
		 ORDER BY added_at DESC`,
	)
	if err != nil {
		return err
	}
	list := make([]Entity, 0, len(rows.Values))
	seen := make(map[string]bool, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) < 17 {
			continue
		}
		key := strings.TrimSpace(platform.SQLString(r[0]))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		list = append(list, Entity{
			Key:        key,
			Platform:   platform.SQLString(r[1]),
			Name:       platform.SQLString(r[2]),
			Avatar:     platform.SQLString(r[3]),
			RoomID:     platform.SQLString(r[4]),
			UID:        platform.SQLString(r[5]),
			URL:        platform.SQLString(r[6]),
			Summary:    platform.SQLString(r[7]),
			LiveTitle:  platform.SQLString(r[8]),
			LiveStatus: platform.SQLString(r[9]),
			LiveOnline: int(platform.SQLInt64(r[10])),
			LiveCover:  platform.SQLString(r[11]),
			IsRecord:   platform.SQLBool(r[12]),
			ShowTime:   platform.SQLString(r[13]),
			AddedAt:    platform.SQLInt64(r[14]),
			CheckedAt:  platform.SQLInt64(r[15]),
			LastError:  platform.SQLString(r[16]),
		})
	}
	s.items = list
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
	} else {
		if entity.AddedAt == 0 {
			entity.AddedAt = nowMs
		}
		saved = entity
	}
	if s.db != nil {
		st := upsertEntityStmt(saved)
		if _, err := s.db.Execute(context.Background(), st.SQL, st.Args...); err != nil {
			return Entity{}, nil, err
		}
	}
	if idx >= 0 {
		s.items[idx] = saved
	} else {
		s.items = append([]Entity{saved}, s.items...)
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
	if s.db != nil {
		if _, err := s.db.Execute(context.Background(), "DELETE FROM subscriptions WHERE key = ?", key); err != nil {
			return false, nil, err
		}
	}
	s.items = append(s.items[:idx], s.items[idx+1:]...)
	snapshot := make([]Entity, len(s.items))
	copy(snapshot, s.items)
	return true, snapshot, nil
}

func (s *store) applyUpdates(updates map[string]Entity) ([]Entity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(updates) == 0 {
		snapshot := make([]Entity, len(s.items))
		copy(snapshot, s.items)
		return snapshot, nil
	}
	stmts := make([]platform.SQLStatement, 0, len(updates))
	nextItems := make([]Entity, len(s.items))
	copy(nextItems, s.items)
	for i, cur := range nextItems {
		if next, ok := updates[cur.Key]; ok {
			next.AddedAt = cur.AddedAt
			nextItems[i] = next
			stmts = append(stmts, upsertEntityStmt(next))
		}
	}
	if s.db != nil && len(stmts) > 0 {
		if err := s.db.Transaction(context.Background(), stmts); err != nil {
			return nil, err
		}
	}
	s.items = nextItems
	snapshot := make([]Entity, len(s.items))
	copy(snapshot, s.items)
	return snapshot, nil
}

func upsertEntityStmt(e Entity) platform.SQLStatement {
	isRec := 0
	if e.IsRecord {
		isRec = 1
	}
	return platform.SQLStatement{
		SQL: `INSERT OR REPLACE INTO subscriptions(
			key, platform, name, avatar, room_id, uid, url, summary,
			live_title, live_status, live_online, live_cover, is_record,
			show_time, added_at, checked_at, last_error
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		Args: []any{
			e.Key, e.Platform, e.Name, e.Avatar, e.RoomID, e.UID, e.URL, e.Summary,
			e.LiveTitle, e.LiveStatus, e.LiveOnline, e.LiveCover, isRec,
			e.ShowTime, e.AddedAt, e.CheckedAt, e.LastError,
		},
	}
}
