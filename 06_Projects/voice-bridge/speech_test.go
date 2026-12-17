package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newSpeechFixture(t *testing.T, transcript string, probe PermissionProbe) (*SpeechInput, string) {
	t.Helper()
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "ptt.wav")
	whisperBin := filepath.Join(dir, "whisper-cli")
	writeStub(t, filepath.Join(dir, "sox"), "#!/bin/sh\nprintf wav > \"$WAV\"\ntrap 'exit 0' INT\nwhile :; do sleep 0.05; done\n")
	writeStub(t, whisperBin, "#!/bin/sh\nprintf '%s\\n' \"$TRANSCRIPT\"\n")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WAV", wavPath)
	t.Setenv("TRANSCRIPT", transcript)
	return NewSpeechInput(Config{WhisperBin: whisperBin, WhisperModel: "model"}, wavPath, probe), wavPath
}

func drainSpeechEvents(in *SpeechInput) []SpeechEvent {
	var events []SpeechEvent
	for {
		select {
		case event, ok := <-in.Events():
			if !ok {
				return events
			}
			events = append(events, event)
		default:
			return events
		}
	}
}

func countSpeechEvents(events []SpeechEvent, eventType SpeechEventType) int {
	count := 0
	for _, event := range events {
		if event.Type == eventType {
			count++
		}
	}
	return count
}

func TestSpeechInputPermissionDenied(t *testing.T) {
	denied := errors.New("permission denied")
	in, wavPath := newSpeechFixture(t, "should not be transcribed", func() error { return denied })
	defer in.Close()

	err := in.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), denied.Error()) {
		t.Fatalf("start error = %v, want permission denied", err)
	}
	if got := in.State(); got != SpeechStateError {
		t.Fatalf("state = %q, want %q", got, SpeechStateError)
	}
	events := drainSpeechEvents(in)
	if len(events) != 1 || events[0].Type != SpeechErrorEvent || !errors.Is(events[0].Err, denied) {
		t.Fatalf("events = %+v, want one permission error", events)
	}
	if _, err := os.Stat(wavPath); !os.IsNotExist(err) {
		t.Fatalf("capture started after denied permission: wav exists (%v)", err)
	}
	in.Abort()
	if got := in.State(); got != SpeechStateError {
		t.Fatalf("abort after denial changed state to %q", got)
	}
	if events := drainSpeechEvents(in); len(events) != 0 {
		t.Fatalf("abort after denial emitted %+v", events)
	}
}

func TestSpeechInputStateTransitionsAndInterimResult(t *testing.T) {
	in, _ := newSpeechFixture(t, "  hello voice  \n", nil)
	defer in.Close()
	if got := in.State(); got != SpeechStateIdle {
		t.Fatalf("initial state = %q, want %q", got, SpeechStateIdle)
	}

	if err := in.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	if got := in.State(); got != SpeechStateListening {
		t.Fatalf("state after start = %q, want %q", got, SpeechStateListening)
	}

	transcript, err := in.Stop()
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if transcript != "hello voice" {
		t.Fatalf("transcript = %q, want hello voice", transcript)
	}
	if got := in.State(); got != SpeechStateIdle {
		t.Fatalf("state after stop = %q, want %q", got, SpeechStateIdle)
	}

	events := drainSpeechEvents(in)
	if len(events) != 3 {
		t.Fatalf("events = %+v, want start, interim result and end", events)
	}
	if events[0].Type != SpeechStartEvent {
		t.Errorf("first event = %q, want start", events[0].Type)
	}
	if events[1].Type != SpeechResultEvent || !events[1].Interim {
		t.Errorf("second event = %+v, want interim result", events[1])
	}
	if events[2].Type != SpeechEndEvent || events[2].Transcript != "hello voice" || events[2].Interim {
		t.Errorf("final event = %+v, want final end with trimmed transcript", events[2])
	}
	if countSpeechEvents(events, SpeechErrorEvent) != 0 {
		t.Errorf("unexpected error events: %+v", events)
	}
}

func TestSpeechInputNoSpeechIsBenign(t *testing.T) {
	in, _ := newSpeechFixture(t, "   \n", nil)
	defer in.Close()
	if err := in.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	transcript, err := in.Stop()
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if transcript != "" {
		t.Fatalf("transcript = %q, want empty", transcript)
	}
	events := drainSpeechEvents(in)
	if countSpeechEvents(events, SpeechErrorEvent) != 0 {
		t.Fatalf("no-speech produced errors: %+v", events)
	}
	end := endEvents(events)
	if len(end) != 1 || end[0].Reason != "no-speech" || end[0].Transcript != "" {
		t.Fatalf("end events = %+v, want one benign no-speech end", end)
	}
	if got := in.State(); got != SpeechStateIdle {
		t.Fatalf("state after no-speech = %q, want %q", got, SpeechStateIdle)
	}
}

func TestSpeechInputAbortWhileIdleIsNoOp(t *testing.T) {
	in, wavPath := newSpeechFixture(t, "hello voice\n", nil)
	defer in.Close()
	in.Abort()
	if got := in.State(); got != SpeechStateIdle {
		t.Fatalf("state after idle abort = %q, want %q", got, SpeechStateIdle)
	}
	if events := drainSpeechEvents(in); len(events) != 0 {
		t.Fatalf("idle abort emitted %+v", events)
	}
	if _, err := os.Stat(wavPath); !os.IsNotExist(err) {
		t.Fatalf("idle abort started capture: wav exists (%v)", err)
	}
}

func TestSpeechInputAbortIsBenign(t *testing.T) {
	in, _ := newSpeechFixture(t, "hello voice\n", nil)
	defer in.Close()
	if err := in.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	in.Abort()
	events := drainSpeechEvents(in)
	if countSpeechEvents(events, SpeechErrorEvent) != 0 {
		t.Fatalf("abort produced errors: %+v", events)
	}
	if countSpeechEvents(events, SpeechEndEvent) != 1 {
		t.Fatalf("abort produced %d end events, want one", countSpeechEvents(events, SpeechEndEvent))
	}
	for _, event := range endEvents(events) {
		if event.Transcript != "" || event.Reason != "aborted" {
			t.Fatalf("aborted end event = %+v, want empty transcript and aborted reason", event)
		}
	}
	if got := in.State(); got != SpeechStateIdle {
		t.Fatalf("state after abort = %q, want %q", got, SpeechStateIdle)
	}
	in.Abort()
	if events := drainSpeechEvents(in); len(events) != 0 {
		t.Fatalf("second abort emitted %+v", events)
	}
	transcript, err := in.Stop()
	if err != nil || transcript != "" {
		t.Fatalf("stop after abort = %q, %v; want empty, nil", transcript, err)
	}
	if events := drainSpeechEvents(in); len(events) != 0 {
		t.Fatalf("stop after abort emitted %+v", events)
	}
}

func TestSpeechInputFinalTranscriptOnceAndCleanup(t *testing.T) {
	in, wavPath := newSpeechFixture(t, "  once only  \n", nil)
	if err := in.Start(context.Background()); err != nil {
		t.Fatalf("start: %v", err)
	}
	transcript, err := in.Stop()
	if err != nil {
		t.Fatalf("stop: %v", err)
	}
	if transcript != "once only" {
		t.Fatalf("transcript = %q, want once only", transcript)
	}
	events := drainSpeechEvents(in)
	final := 0
	for _, event := range endEvents(events) {
		if event.Transcript == "once only" {
			final++
		}
	}
	if final != 1 {
		t.Fatalf("final transcript emitted %d times, want 1", final)
	}
	if err := in.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := os.Stat(wavPath); !os.IsNotExist(err) {
		t.Fatalf("wav file remains after close (%v)", err)
	}
	select {
	case _, ok := <-in.Events():
		if ok {
			t.Fatal("events channel still open after close")
		}
	case <-time.After(time.Second):
		t.Fatal("events channel not closed")
	}
}

func endEvents(events []SpeechEvent) []SpeechEvent {
	var ends []SpeechEvent
	for _, event := range events {
		if event.Type == SpeechEndEvent {
			ends = append(ends, event)
		}
	}
	return ends
}
