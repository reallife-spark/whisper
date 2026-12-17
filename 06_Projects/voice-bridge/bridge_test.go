package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCreateSessionAndSendPromptAsync(t *testing.T) {
	var gotPrompt, gotPath, gotUser, gotPassword string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPassword, _ = r.BasicAuth()
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/session":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"sess-1"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/session/sess-1/prompt_async":
			var payload struct {
				Parts []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"parts"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode prompt: %v", err)
			}
			if len(payload.Parts) == 1 {
				gotPrompt = payload.Parts[0].Text
			}
			gotPath = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewClient(Config{BaseURL: server.URL, Username: "opencode", Password: "stub-secret"})
	ctx := context.Background()
	sessionID, err := client.CreateSession(ctx)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	if sessionID != "sess-1" {
		t.Fatalf("session id = %q, want sess-1", sessionID)
	}
	if err := client.SendPromptAsync(ctx, sessionID, "hello voice"); err != nil {
		t.Fatalf("send prompt: %v", err)
	}
	if gotPrompt != "hello voice" {
		t.Errorf("prompt = %q, want hello voice", gotPrompt)
	}
	if gotPath != "/session/sess-1/prompt_async" {
		t.Errorf("path = %q", gotPath)
	}
	if gotUser != "opencode" || gotPassword != "stub-secret" {
		t.Errorf("basic auth = %q/%q", gotUser, gotPassword)
	}
}

func TestListenSpeaksSanitizedTextOnIdle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/event" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("server does not support flushing")
			return
		}
		busyEvent, _ := json.Marshal(map[string]any{
			"type": "session.status",
			"properties": map[string]any{
				"sessionID": "sess-1",
				"status":    map[string]any{"type": "busy"},
			},
		})
		textEvent, _ := json.Marshal(map[string]any{
			"type": "message.part.updated",
			"properties": map[string]any{
				"part": map[string]any{"type": "text", "text": "Hello **world**\n```go\nfmt.Println()\n```\n"},
			},
		})
		statusEvent, _ := json.Marshal(map[string]any{
			"type": "session.status",
			"properties": map[string]any{
				"sessionID": "sess-1",
				"status":    map[string]any{"type": "idle"},
			},
		})
		events := []string{"data: " + string(busyEvent), "data: " + string(textEvent), "data: " + string(statusEvent)}
		for _, event := range events {
			fmt.Fprintln(w, event)
			fmt.Fprintln(w)
			flusher.Flush()
		}
	}))
	defer server.Close()

	client := NewClient(Config{BaseURL: server.URL})
	var spoken []string
	if err := client.Listen(context.Background(), "sess-1", func(text string) error {
		spoken = append(spoken, text)
		return nil
	}); err != nil {
		t.Fatalf("listen: %v", err)
	}
	if len(spoken) != 1 {
		t.Fatalf("speech calls = %d, want 1", len(spoken))
	}
	got := spoken[0]
	for _, want := range []string{"Hello world", "Code block omitted."} {
		if !strings.Contains(got, want) {
			t.Errorf("spoken text %q does not contain %q", got, want)
		}
	}
	for _, unwanted := range []string{"fmt.Println", "```", "**"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("spoken text %q still contains %q", got, unwanted)
		}
	}
}

// listenWithEvents runs a stub SSE stream and returns the sanitized texts the
// bridge chose to speak. Each event is a `type` plus `properties` map.
func listenWithEvents(t *testing.T, events ...map[string]any) []string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/event" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("server does not support flushing")
			return
		}
		for _, event := range events {
			line, err := json.Marshal(event)
			if err != nil {
				t.Errorf("marshal event: %v", err)
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", line)
			flusher.Flush()
		}
	}))
	t.Cleanup(server.Close)

	client := NewClient(Config{BaseURL: server.URL})
	var spoken []string
	if err := client.Listen(context.Background(), "sess-1", func(text string) error {
		spoken = append(spoken, text)
		return nil
	}); err != nil {
		t.Fatalf("listen: %v", err)
	}
	return spoken
}

func statusEvent(status string) map[string]any {
	return map[string]any{
		"type": "session.status",
		"properties": map[string]any{
			"sessionID": "sess-1",
			"status":    map[string]any{"type": status},
		},
	}
}

func textEvent(text string) map[string]any {
	return map[string]any{
		"type":       "message.part.updated",
		"properties": map[string]any{"part": map[string]any{"type": "text", "text": text}},
	}
}

func TestListenStaysSilentExceptOnGenuineCompletion(t *testing.T) {
	cases := []struct {
		name   string
		events []map[string]any
		want   int
	}{
		{
			name:   "idle without a preceding busy",
			events: []map[string]any{textEvent("stale"), statusEvent("idle")},
			want:   0,
		},
		{
			name:   "aborted turn",
			events: []map[string]any{statusEvent("busy"), textEvent("partial"), map[string]any{"type": "session.aborted", "properties": map[string]any{"sessionID": "sess-1"}}, statusEvent("idle")},
			want:   0,
		},
		{
			name:   "errored turn",
			events: []map[string]any{statusEvent("busy"), textEvent("partial"), map[string]any{"type": "session.error", "properties": map[string]any{"sessionID": "sess-1", "error": map[string]any{"message": "failed"}}}, statusEvent("idle")},
			want:   0,
		},
		{
			name:   "text after error does not leak into the next idle",
			events: []map[string]any{statusEvent("busy"), map[string]any{"type": "session.error", "properties": map[string]any{"sessionID": "sess-1"}}, textEvent("stale"), statusEvent("idle")},
			want:   0,
		},
		{
			name:   "a fresh busy turn speaks once",
			events: []map[string]any{statusEvent("busy"), textEvent("first"), statusEvent("idle"), statusEvent("idle")},
			want:   1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spoken := listenWithEvents(t, tc.events...)
			if len(spoken) != tc.want {
				t.Fatalf("speech calls = %d, want %d: %q", len(spoken), tc.want, spoken)
			}
			if tc.want == 1 && spoken[0] != "first" {
				t.Fatalf("spoken = %q, want first", spoken[0])
			}
		})
	}
}

func TestSanitizeRemovesMarkdownAndCodeBlocks(t *testing.T) {
	got := Sanitize("### Title\n**bold**\n```go\nsecret-code\n```")
	if strings.Contains(got, "secret-code") || strings.Contains(got, "```") || strings.Contains(got, "**") || strings.Contains(got, "#") {
		t.Fatalf("sanitize left markup: %q", got)
	}
	if !strings.Contains(got, "Code block omitted.") || !strings.Contains(got, "bold") {
		t.Fatalf("sanitize output = %q", got)
	}
}

func TestCaptureAndTranscribeWithStubBinaries(t *testing.T) {
	dir := t.TempDir()
	writeStub(t, filepath.Join(dir, "sox"), "#!/bin/sh\ntrap 'exit 0' INT\nwhile :; do sleep 0.05; done\n")
	writeStub(t, filepath.Join(dir, "whisper-cli"), "#!/bin/sh\nprintf 'stub transcript\\n'\n")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	stop := make(chan struct{})
	done := make(chan error, 1)
	wavPath := filepath.Join(dir, "ptt.wav")
	go func() { done <- Capture(stop, wavPath) }()
	close(stop)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("capture: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("capture did not stop")
	}

	transcript, err := Transcribe(filepath.Join(dir, "whisper-cli"), "model", wavPath)
	if err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if transcript != "stub transcript" {
		t.Fatalf("transcript = %q", transcript)
	}
}

func TestSpeakWithStubBinaries(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "played.raw")
	writeStub(t, filepath.Join(dir, "piper"), "#!/bin/sh\ncat\n")
	writeStub(t, filepath.Join(dir, "aplay"), "#!/bin/sh\ncat > \"$OUT\"\n")
	t.Setenv("OUT", outPath)

	cfg := Config{
		PiperBin:   filepath.Join(dir, "piper"),
		PiperModel: "voice.onnx",
		PlayerBin:  filepath.Join(dir, "aplay"),
	}
	if err := Speak(cfg, "hello voice"); err != nil {
		t.Fatalf("speak: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read played audio: %v", err)
	}
	if string(data) != "hello voice" {
		t.Fatalf("played %q", string(data))
	}
}

func TestSpeakUsesWorkerAndFallsBackToLocalPiper(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "played.raw")
	writeStub(t, filepath.Join(dir, "piper"), "#!/bin/sh\nprintf 'local-pcm'\n")
	writeStub(t, filepath.Join(dir, "aplay"), "#!/bin/sh\ncat > \"$OUT\"\n")
	t.Setenv("OUT", outPath)

	worker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/synthesize" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, "worker-pcm")
	}))
	cfg := Config{
		PiperBin:   filepath.Join(dir, "piper"),
		PiperModel: "voice.onnx",
		PiperURL:   worker.URL,
		PlayerBin:  filepath.Join(dir, "aplay"),
	}
	if err := Speak(cfg, "hello voice"); err != nil {
		t.Fatalf("speak via worker: %v", err)
	}
	played, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read played audio: %v", err)
	}
	if string(played) != "worker-pcm" {
		t.Fatalf("worker playback = %q", played)
	}

	worker.Close()
	if err := Speak(cfg, "hello voice"); err != nil {
		t.Fatalf("speak via fallback: %v", err)
	}
	played, err = os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read fallback audio: %v", err)
	}
	if string(played) != "local-pcm" {
		t.Fatalf("fallback playback = %q", played)
	}
}

func writeStub(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write stub %s: %v", path, err)
	}
}
