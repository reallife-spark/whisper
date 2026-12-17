package main

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestContainsWordMatchesWholeWordsOnly(t *testing.T) {
	cases := []struct {
		text, word string
		want       bool
	}{
		{"Computer, start listening.", "computer", true},
		{"COMPUTER", "Computer", true},
		{"computation continues", "computer", false},
		{"", "computer", false},
		{"hello", "", false},
	}
	for _, tc := range cases {
		if got := ContainsWord(tc.text, tc.word); got != tc.want {
			t.Errorf("ContainsWord(%q, %q) = %v, want %v", tc.text, tc.word, got, tc.want)
		}
	}
}

func TestListenForWakeWordTriggersOnTranscribedWord(t *testing.T) {
	dir := t.TempDir()
	writeStub(t, filepath.Join(dir, "sox"), "#!/bin/sh\ntrap 'exit 0' INT\nwhile :; do sleep 0.05; done\n")
	writeStub(t, filepath.Join(dir, "whisper-cli"), "#!/bin/sh\nprintf 'Computer, start listening.\\n'\n")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	cfg := Config{
		WhisperBin:   filepath.Join(dir, "whisper-cli"),
		WhisperModel: "model",
	}
	errStop := errors.New("triggered")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	triggers := 0
	err := ListenForWakeWord(ctx, cfg, "computer", 50*time.Millisecond, func() error {
		triggers++
		return errStop
	})
	if !errors.Is(err, errStop) || triggers != 1 {
		t.Fatalf("err=%v triggers=%d", err, triggers)
	}
}

func TestListenSpokenDecisionUsesLocalTranscription(t *testing.T) {
	dir := t.TempDir()
	writeStub(t, filepath.Join(dir, "sox"), "#!/bin/sh\ntrap 'exit 0' INT\nwhile :; do sleep 0.05; done\n")
	writeStub(t, filepath.Join(dir, "whisper-cli"), "#!/bin/sh\nprintf 'approve.\\n'\n")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	cfg := Config{
		WhisperBin:   filepath.Join(dir, "whisper-cli"),
		WhisperModel: "model",
	}
	answer, err := ListenSpokenDecision(context.Background(), cfg, 50*time.Millisecond)
	if err != nil {
		t.Fatalf("listen answer: %v", err)
	}
	if DecisionFromSpeech(answer) != "once" {
		t.Fatalf("answer %q did not map to approval", answer)
	}
}

func writeHotkeyFile(t *testing.T, path string, event inputEvent) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create event file: %v", err)
	}
	defer file.Close()
	if err := binary.Write(file, binary.LittleEndian, event); err != nil {
		t.Fatalf("write event: %v", err)
	}
}

func TestHotkeyWaitsForConfiguredKeyPress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "event0")
	writeHotkeyFile(t, path, inputEvent{Type: 1, Code: 97, Value: 1})
	hotkey, err := OpenHotkey(path, 97)
	if err != nil {
		t.Fatalf("open hotkey: %v", err)
	}
	defer hotkey.Close()
	if err := hotkey.Wait(context.Background()); err != nil {
		t.Fatalf("wait: %v", err)
	}
}

func TestIsHotkeyPressOnlyMatchesConfiguredPress(t *testing.T) {
	cases := []struct {
		event inputEvent
		want  bool
	}{
		{inputEvent{Type: 1, Code: 97, Value: 1}, true},
		{inputEvent{Type: 1, Code: 97, Value: 0}, false},
		{inputEvent{Type: 1, Code: 113, Value: 1}, false},
		{inputEvent{Type: 2, Code: 97, Value: 1}, false},
	}
	for _, tc := range cases {
		if got := isHotkeyPress(tc.event, 97); got != tc.want {
			t.Errorf("isHotkeyPress(%+v) = %v, want %v", tc.event, got, tc.want)
		}
	}
}

func TestHandsfreeFlagsDefaultToOff(t *testing.T) {
	flags := HandsfreeFlags{}
	if flags.Enabled() {
		t.Fatal("empty flags must leave all triggers off")
	}
	wake := HandsfreeFlags{WakeWord: "computer"}
	hotkey := HandsfreeFlags{HotkeyDevice: "/dev/input/event4"}
	approvalOnly := HandsfreeFlags{SpokenApproval: true}
	if !wake.Enabled() || !hotkey.Enabled() {
		t.Fatal("configured triggers must be enabled")
	}
	if approvalOnly.Enabled() {
		t.Fatal("spoken approval alone must not enable a trigger")
	}
}
