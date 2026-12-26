package main

import (
	"errors"
	"sync"
	"time"

	"agentrelay/internal/protocol"
)

// The agent serializes peer mutations. Correlate each write with a single
// reply so stale or duplicate acknowledgements cannot commit another edit.
type trustSync struct {
	emit    func(any) error
	timeout time.Duration
	mu      sync.Mutex
	seq     uint64
	pending chan error
}

func (s *trustSync) save(peers []protocol.TrustedPeer) error {
	s.mu.Lock()
	if s.pending != nil {
		s.mu.Unlock()
		return errors.New("白名单正在保存")
	}
	s.seq++
	id := s.seq
	ch := make(chan error, 1)
	s.pending = ch
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.pending = nil; s.mu.Unlock() }()
	if err := s.emit(map[string]any{"event": "trusted_peers_sync", "id": id, "peers": peers}); err != nil {
		return err
	}
	select {
	case err := <-ch:
		return err
	case <-time.After(s.timeout):
		return errors.New("等待 Android 写入确认超时")
	}
}

func (s *trustSync) result(id uint64, ok bool, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != s.seq || s.pending == nil {
		return
	}
	var err error
	if !ok {
		if reason == "" {
			reason = "Android 未保存白名单"
		}
		err = errors.New(reason)
	}
	select {
	case s.pending <- err:
	default:
	}
}
