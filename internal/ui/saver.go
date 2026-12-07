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
	saved    settings.Settings
	pending  *settings.Settings
	running  bool
	idleCond *sync.Cond
}

func NewSaver(initial settings.Settings, path string, onError func(error)) *Saver {
	s := &Saver{
		path:    path,
		onError: onError,
		saved:   initial.Clone(),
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
	for {
		s.mu.Lock()
		next := s.pending
		s.pending = nil
		if next == nil {
			s.running = false
			s.idleCond.Broadcast()
			s.mu.Unlock()
			return
		}
		prev := s.saved
		s.mu.Unlock()

		err := s.write(*next, prev)
		if err != nil {
			if s.onError != nil {
				s.onError(err)
			}
		} else {
			s.mu.Lock()
			s.saved = *next
			s.mu.Unlock()
		}
	}
}

func (s *Saver) write(next, prev settings.Settings) error {
	if err := native.SaveCredentials(next.Credentials, prev.Credentials); err != nil {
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
	next := s.pending
	s.pending = nil
	prev := s.saved
	s.mu.Unlock()
	if next == nil {
		return nil
	}
	return s.write(*next, prev)
}
