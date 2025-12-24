package main

import (
	"log"
	"os"
	"os/exec"
	"sync"
)

type UserStatus string

const (
	StatusOffline   UserStatus = "offline"
	StatusRecording UserStatus = "recording"
)

type Recorder struct {
	User   string
	Cmd    *exec.Cmd
	PID    int
	Status UserStatus
}

type StateManager struct {
	recorders map[string]*Recorder
	mu        sync.Mutex
}

func NewStateManager() *StateManager {
	return &StateManager{
		recorders: make(map[string]*Recorder),
	}
}

func (s *StateManager) EnsureRecording(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if rec, ok := s.recorders[user]; ok && rec.Status == StatusRecording {
		return
	}

	cmd := exec.Command("sleep", "999999")

	if err := cmd.Start(); err != nil {
		log.Printf("failed to start recorder for %s: %v", user, err)
		return
	}

	rec := &Recorder{
		User:   user,
		Cmd:    cmd,
		PID:    cmd.Process.Pid,
		Status: StatusRecording,
	}

	s.recorders[user] = rec

	log.Printf("started recorder for %s (pid=%d)", user, rec.PID)

	go s.wait(user, cmd)
}

func (s *StateManager) wait(user string, cmd *exec.Cmd) {
	err := cmd.Wait()

	s.mu.Lock()
	defer s.mu.Unlock()

	if err != nil {
		log.Printf("recorder for %s exited with error: %v", user, err)
	} else {
		log.Printf("recorder for %s exited normally", user)
	}

	delete(s.recorders, user)
}

func (s *StateManager) StopAll() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for user, rec := range s.recorders {
		if rec.Cmd.Process == nil {
			continue
		}

		log.Printf("stopping recorder for %s (pid=%d)", user, rec.PID)
		_ = rec.Cmd.Process.Signal(os.Interrupt)
	}
}
