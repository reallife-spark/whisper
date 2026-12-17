package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeStub(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}
}

func stubWhisper(t *testing.T, dir string) (string, string) {
	t.Helper()
	argsFile := filepath.Join(dir, "args.txt")
	bin := filepath.Join(dir, "whisper-cli")
	writeStub(t, bin, `#!/bin/sh
out=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "-of" ]; then out="$arg"; fi
  prev="$arg"
done
printf '%s\n' "$@" > "$ARGS_FILE"
printf '%s\n' "$STUB_TEXT" > "$out.txt"
`)
	t.Setenv("ARGS_FILE", argsFile)
	t.Setenv("STUB_TEXT", "Hello world from whisper")
	return bin, argsFile
}

func pocketServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/recordings", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("authorization = %q", got)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": []map[string]any{{
				"id":           "rec-1",
				"title":        "Team sync",
				"recording_at": "2026-12-05T09:00:00Z",
				"created_at":   "2026-12-05T09:00:00Z",
				"updated_at":   "2026-12-05T10:00:00Z",
				"duration":     60,
				"language":     "de",
			}},
			"pagination": map[string]any{"total": 1, "total_pages": 1},
		})
	})
	mux.HandleFunc("/recordings/rec-1", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data": map[string]any{
				"id":           "rec-1",
				"title":        "Team sync",
				"recording_at": "2026-12-05T09:00:00Z",
				"updated_at":   "2026-12-05T10:00:00Z",
				"duration":     60,
				"language":     "de",
				"transcript":   map[string]any{"text": "Hallo Welt", "segments": []any{}},
				"summarizations": map[string]any{
					"s1": map[string]any{
						"processingStatus": "completed",
						"v2":               map[string]any{"summary": map[string]any{"markdown": "## Summary\n- point"}},
					},
				},
			},
		})
	})
	mux.HandleFunc("/recordings/rec-1/audio-url", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data":    map[string]any{"signed_url": "http://" + r.Host + "/audio.mp3"},
		})
	})
	mux.HandleFunc("/audio.mp3", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ID3-test-audio"))
	})
	return httptest.NewServer(mux)
}

func TestRunIngestsAndTranslates(t *testing.T) {
	server := pocketServer(t)
	defer server.Close()
	dir := t.TempDir()
	bin, argsFile := stubWhisper(t, dir)

	cfg := Config{
		APIBase:      server.URL,
		APIKey:       "test-key",
		WhisperBin:   bin,
		WhisperModel: "model",
		CacheDir:     filepath.Join(dir, "cache"),
		StatePath:    filepath.Join(dir, "state.json"),
		Translate:    true,
	}
	results, err := Run(context.Background(), cfg)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	result := results[0]
	if result.PocketID != "rec-1" || result.WhisperText != "Hello world from whisper" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if !result.WhisperTranslated {
		t.Fatal("expected whisper translation flag")
	}
	if !strings.Contains(result.PocketSummary, "point") {
		t.Fatalf("summary = %q", result.PocketSummary)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "-tr") {
		t.Fatalf("whisper args missing -tr: %s", args)
	}

	again, err := Run(context.Background(), cfg)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("second run results = %d, want 0", len(again))
	}
	if _, err := os.Stat(filepath.Join(cfg.CacheDir, "rec-1.mp3")); !os.IsNotExist(err) {
		t.Fatal("audio should be removed without --keep-audio")
	}
}

func TestTranscribeWithoutTranslate(t *testing.T) {
	dir := t.TempDir()
	bin, argsFile := stubWhisper(t, dir)
	text, err := Transcribe(context.Background(), bin, "model", filepath.Join(dir, "input.mp3"), dir, false)
	if err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if text != "Hello world from whisper" {
		t.Fatalf("text = %q", text)
	}
	args, _ := os.ReadFile(argsFile)
	if strings.Contains(string(args), "-tr") {
		t.Fatalf("unexpected -tr in args: %s", args)
	}
}

func TestHasSpeechRejectsSilenceDots(t *testing.T) {
	if hasSpeech("... ... …") {
		t.Fatal("dots must not count as speech")
	}
	if !hasSpeech("Hallo Welt") {
		t.Fatal("letters must count as speech")
	}
}
