package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// SpeechState is the public state of one SpeechInput turn.
type SpeechState string

const (
	SpeechStateIdle      SpeechState = "idle"
	SpeechStateListening SpeechState = "listening"
	SpeechStateError     SpeechState = "error"
)

// SpeechEventType names the observable lifecycle events.
type SpeechEventType string

const (
	SpeechStartEvent  SpeechEventType = "start"
	SpeechResultEvent SpeechEventType = "result"
	SpeechEndEvent    SpeechEventType = "end"
	SpeechErrorEvent  SpeechEventType = "error"
)

// SpeechEvent is one lifecycle event. Result events carry Interim=true; End
// carries the final trimmed transcript, or an empty transcript with a benign
// Reason of "no-speech" or "aborted". Error events never carry a transcript.
type SpeechEvent struct {
	Type       SpeechEventType
	Transcript string
	Interim    bool
	Reason     string
	Err        error
}

// PermissionProbe gates an explicit Start before any capture begins.
type PermissionProbe func() error

// DefaultPermissionProbe checks local tool availability without opening an
// audio device. Operating-system microphone permission is granted when
// Capture runs; callers may inject a stricter probe.
func DefaultPermissionProbe(cfg Config) PermissionProbe {
	return func() error {
		for _, bin := range []string{"sox", cfg.WhisperBin} {
			if _, err := exec.LookPath(bin); err != nil {
				return fmt.Errorf("speech permission: %s unavailable: %w", bin, err)
			}
		}
		return nil
	}
}

type speechOutcome struct {
	transcript string
	reason     string
	err        error
}

// SpeechInput is the single-turn speech state machine shared by Enter and
// hands-free triggers. It reuses Capture and Transcribe; offline capture has
// no partial recognition, so Start emits one empty interim Result event and
// End emits the final trimmed transcript exactly once.
type SpeechInput struct {
	cfg     Config
	wavPath string
	probe   PermissionProbe
	events  chan SpeechEvent

	mu           sync.Mutex
	state        SpeechState
	started      bool
	aborted      bool
	stop         chan struct{}
	done         chan speechOutcome
	closed       bool
	eventsClosed bool
}

// NewSpeechInput builds a speech input for one temporary wav path. A nil probe
// uses DefaultPermissionProbe.
func NewSpeechInput(cfg Config, wavPath string, probe PermissionProbe) *SpeechInput {
	if probe == nil {
		probe = DefaultPermissionProbe(cfg)
	}
	return &SpeechInput{
		cfg:     cfg,
		wavPath: wavPath,
		probe:   probe,
		events:  make(chan SpeechEvent, 16),
		state:   SpeechStateIdle,
	}
}

// State reports the current state without consuming events.
func (s *SpeechInput) State() SpeechState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Events exposes the lifecycle stream. It is closed by Close.
func (s *SpeechInput) Events() <-chan SpeechEvent { return s.events }

func (s *SpeechInput) emit(event SpeechEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.events <- event
}

// Start runs the permission probe and, if granted, starts one capture. It
// refuses a second concurrent Start on this instance.
func (s *SpeechInput) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return fmt.Errorf("speech input is closed")
	}
	if s.state == SpeechStateListening || s.stop != nil {
		s.mu.Unlock()
		return fmt.Errorf("speech input already listening")
	}
	probe := s.probe
	s.mu.Unlock()

	if err := probe(); err != nil {
		s.mu.Lock()
		s.state = SpeechStateError
		s.mu.Unlock()
		s.emit(SpeechEvent{Type: SpeechErrorEvent, Err: err})
		return err
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return fmt.Errorf("speech input is closed")
	}
	stop := make(chan struct{})
	done := make(chan speechOutcome, 1)
	s.stop = stop
	s.done = done
	s.state = SpeechStateListening
	s.started = true
	s.aborted = false
	s.mu.Unlock()

	s.emit(SpeechEvent{Type: SpeechStartEvent})
	s.emit(SpeechEvent{Type: SpeechResultEvent, Interim: true})

	go s.run(ctx, stop, done)
	go func() {
		select {
		case <-ctx.Done():
			s.finish(true)
		case <-done:
		}
	}()
	return nil
}

func (s *SpeechInput) run(ctx context.Context, stop <-chan struct{}, done chan<- speechOutcome) {
	captureErr := Capture(stop, s.wavPath)
	s.mu.Lock()
	aborted := s.aborted
	s.mu.Unlock()

	outcome := speechOutcome{}
	switch {
	case aborted:
		outcome.reason = "aborted"
	case captureErr != nil:
		outcome.err = captureErr
	default:
		transcript, err := Transcribe(s.cfg.WhisperBin, s.cfg.WhisperModel, s.wavPath)
		switch {
		case err != nil:
			outcome.err = err
		case strings.TrimSpace(transcript) == "":
			outcome.reason = "no-speech"
		default:
			outcome.transcript = strings.TrimSpace(transcript)
		}
	}

	s.mu.Lock()
	if outcome.err != nil {
		s.state = SpeechStateError
	} else if s.state == SpeechStateListening {
		s.state = SpeechStateIdle
	}
	s.started = false
	s.stop = nil
	s.done = nil
	s.mu.Unlock()

	if outcome.err != nil {
		s.emit(SpeechEvent{Type: SpeechErrorEvent, Err: outcome.err})
	} else {
		s.emit(SpeechEvent{Type: SpeechEndEvent, Transcript: outcome.transcript, Reason: outcome.reason})
	}
	done <- outcome
}

// finish closes the capture stop channel once for Stop, Abort or Close. It
// reports false unless this instance started listening.
func (s *SpeechInput) finish(abort bool) (<-chan speechOutcome, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started || s.state != SpeechStateListening || s.stop == nil {
		return nil, false
	}
	if abort {
		s.aborted = true
	}
	close(s.stop)
	done := s.done
	s.stop = nil
	return done, true
}

// Stop ends this turn and returns its final transcript. Benign no-speech and
// aborted turns return an empty transcript with no error.
func (s *SpeechInput) Stop() (string, error) {
	done, ok := s.finish(false)
	if !ok {
		return "", nil
	}
	outcome := <-done
	return outcome.transcript, outcome.err
}

// Abort discards this turn. It is a no-op unless this instance started
// listening, and it never produces a transcript or an error event.
func (s *SpeechInput) Abort() {
	done, ok := s.finish(true)
	if !ok {
		return
	}
	<-done
}

// Close aborts any active turn, removes the temporary wav file and closes the
// event stream.
func (s *SpeechInput) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()

	finished := true
	if done, ok := s.finish(true); ok {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			finished = false
		}
	}
	removeErr := os.Remove(s.wavPath)
	if removeErr != nil && !os.IsNotExist(removeErr) {
		return removeErr
	}

	s.mu.Lock()
	if finished && !s.eventsClosed {
		s.eventsClosed = true
		close(s.events)
	}
	s.mu.Unlock()
	if !finished {
		return fmt.Errorf("speech capture did not stop before close")
	}
	return nil
}
