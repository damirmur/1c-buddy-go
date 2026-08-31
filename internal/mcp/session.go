package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

type session struct {
	id        string
	created   int64
	lastSeen  int64
}

type sessionStore struct {
	mu      sync.Mutex
	sessions map[string]*session
	ttl      int64
}

func newSessionStore(ttlSeconds int) *sessionStore {
	return &sessionStore{sessions: map[string]*session{}, ttl: int64(ttlSeconds)}
}

func (s *sessionStore) create() *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := randHex()
	now := time.Now().Unix()
	ss := &session{id: id, created: now, lastSeen: now}
	s.sessions[id] = ss
	return ss
}

func (s *sessionStore) get(id string) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.sessions[id]
	if !ok {
		return nil
	}
	if time.Now().Unix()-ss.lastSeen > s.ttl {
		delete(s.sessions, id)
		return nil
	}
	ss.lastSeen = time.Now().Unix()
	return ss
}

func randHex() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
