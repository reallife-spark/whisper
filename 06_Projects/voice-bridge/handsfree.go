package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// HandsfreeFlags gates every trigger and spoken approval path. All are off by
// default so the bridge keeps its explicit Enter-to-record behaviour.
type HandsfreeFlags struct {
	WakeWord       string
	WakeDuration   time.Duration
	HotkeyDevice   string
	HotkeyCode     uint16
	SpokenApproval bool
}

// Enabled reports whether any hands-free trigger was configured.
func (f HandsfreeFlags) Enabled() bool {
	return f.WakeWord != "" || f.HotkeyDevice != ""
}

// ContainsWord matches a wake word as a whole word, case-insensitively.
func ContainsWord(text, word string) bool {
	if strings.TrimSpace(word) == "" {
		return false
	}
	pattern := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(strings.TrimSpace(word)) + `\b`)
	return pattern.MatchString(text)
}

// ListenForWakeWord records short clips and transcribes them locally until the
// configured word is heard. It is a flag-gated always-listening loop; no
// audio is sent anywhere off the machine.
func ListenForWakeWord(ctx context.Context, cfg Config, word string, duration time.Duration, onTrigger func() error) error {
	if strings.TrimSpace(word) == "" {
		return fmt.Errorf("wake word is empty")
	}
	if duration <= 0 {
		duration = 2 * time.Second
	}
	wavPath := filepath.Join(os.TempDir(), "opencode_wake.wav")
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		stop := make(chan struct{})
		done := make(chan error, 1)
		go func() { done <- Capture(stop, wavPath) }()

		timer := time.NewTimer(duration)
		select {
		case <-timer.C:
			close(stop)
		case <-ctx.Done():
			timer.Stop()
			close(stop)
			<-done
			return ctx.Err()
		}
		if err := <-done; err != nil {
			return err
		}
		transcript, err := Transcribe(cfg.WhisperBin, cfg.WhisperModel, wavPath)
		if err != nil {
			return err
		}
		if ContainsWord(transcript, word) {
			if err := onTrigger(); err != nil {
				return err
			}
		}
	}
}

// ListenSpokenDecision records one short answer and transcribes it locally.
func ListenSpokenDecision(ctx context.Context, cfg Config, duration time.Duration) (string, error) {
	if duration <= 0 {
		duration = 3 * time.Second
	}
	wavPath := filepath.Join(os.TempDir(), "opencode_answer.wav")
	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- Capture(stop, wavPath) }()
	timer := time.NewTimer(duration)
	select {
	case <-timer.C:
		close(stop)
	case <-ctx.Done():
		timer.Stop()
		close(stop)
		<-done
		return "", ctx.Err()
	}
	if err := <-done; err != nil {
		return "", err
	}
	return Transcribe(cfg.WhisperBin, cfg.WhisperModel, wavPath)
}

// inputEvent is the standard Linux evdev event layout (little endian).
type inputEvent struct {
	Sec   int64
	Usec  int64
	Type  uint16
	Code  uint16
	Value int32
}

// Hotkey reads a Linux input device for one key press.
type Hotkey struct {
	file *os.File
	code uint16
}

// OpenHotkey opens an evdev device such as /dev/input/event4.
func OpenHotkey(device string, code uint16) (*Hotkey, error) {
	if device == "" {
		return nil, fmt.Errorf("hotkey device is empty")
	}
	file, err := os.Open(device)
	if err != nil {
		return nil, err
	}
	return &Hotkey{file: file, code: code}, nil
}

func (h *Hotkey) Close() error { return h.file.Close() }

func isHotkeyPress(event inputEvent, code uint16) bool {
	return event.Type == 1 && event.Code == code && event.Value == 1 // EV_KEY, press
}

// Wait blocks until the configured key is pressed or the context is cancelled.
func (h *Hotkey) Wait(ctx context.Context) error {
	events := make(chan struct{}, 1)
	errs := make(chan error, 1)
	go func() {
		for {
			var event inputEvent
			if err := binary.Read(h.file, binary.LittleEndian, &event); err != nil {
				errs <- err
				return
			}
			if isHotkeyPress(event, h.code) {
				events <- struct{}{}
				return
			}
		}
	}()
	select {
	case <-events:
		return nil
	case err := <-errs:
		return err
	case <-ctx.Done():
		_ = h.Close()
		return ctx.Err()
	}
}
