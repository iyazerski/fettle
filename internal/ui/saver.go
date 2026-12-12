package ui

import (
	"fmt"
	"sync"

	"github.com/iyazerski/fettle/internal/native"
	"github.com/iyazerski/fettle/internal/settings"
)

// Saver persists settings.json and Keychain credentials off the UI thread,
// coalescing rapid edits while guaranteeing a clean flush on quit.
type Saver struct {
	path    string
	onError func(error)

	mu       sync.Mutex
	saved    settings.Credentials
	pending  *settings.Settings
	running  bool
	lastErr  error
	idleCond *sync.Cond
}

func NewSaver(initial settings.Settings, path string, onError func(error)) *Saver {
	s := &Saver{
		path:    path,
		onError: onError,
		saved:   settings.Credentials{ChatGPT: initial.Credentials.ChatGPT.Clone(), APIKey: initial.Credentials.APIKey},
	}
	s.idleCond = sync.NewCond(&s.mu)
	return s
}

func (s *Saver) Save(cur settings.Settings) {
	snap := cur.Clone()
	s.mu.Lock()
	s.pending = &snap
	if !s.running {
		s.running = true
		go s.drain()
	}
	s.mu.Unlock()
}

func (s *Saver) drain() {
	s.mu.Lock()
	for s.pending != nil {
		next := s.pending
		s.pending = nil
		s.mu.Unlock()

		err := s.write(*next)
		s.mu.Lock()
		s.lastErr = err
	}
	err := s.lastErr
	s.running = false
	s.idleCond.Broadcast()
	s.mu.Unlock()

	// RunOnMain waits for the UI thread, which may be waiting in Flush.
	if err != nil && s.onError != nil {
		s.onError(err)
	}
}

func (s *Saver) write(next settings.Settings) error {
	if err := native.SaveCredentials(next.Credentials, &s.saved); err != nil {
		return err
	}
	if err := next.Save(s.path); err != nil {
		return fmt.Errorf("saving settings: %w", err)
	}
	return nil
}

func (s *Saver) Flush() error {
	s.mu.Lock()
	for s.running {
		s.idleCond.Wait()
	}
	err := s.lastErr
	s.mu.Unlock()
	return err
}
