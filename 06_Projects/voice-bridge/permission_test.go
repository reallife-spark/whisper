package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListenWithPermissionsAndSpokenReply(t *testing.T) {
	var replyPath, replyBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/event":
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, ok := w.(http.Flusher)
			if !ok {
				t.Error("server does not support flushing")
				return
			}
			events := []map[string]any{
				{"type": "permission.asked", "properties": map[string]any{
					"id": "per_1", "sessionID": "sess-1", "permission": "bash", "patterns": []string{"git status *"},
				}},
				{"type": "permission.asked", "properties": map[string]any{
					"id": "per_other", "sessionID": "sess-2", "permission": "bash",
				}},
			}
			for _, event := range events {
				encoded, _ := json.Marshal(event)
				fmt.Fprintf(w, "data: %s\n\n", encoded)
				flusher.Flush()
			}
		case r.Method == http.MethodPost && r.URL.Path == "/session/sess-1/permissions/per_1":
			buf, _ := io.ReadAll(r.Body)
			replyPath, replyBody = r.URL.Path, string(buf)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, "true")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewClient(Config{BaseURL: server.URL})
	var asked []PermissionRequest
	onPermission := func(req PermissionRequest) error {
		asked = append(asked, req)
		decision := DecisionFromSpeech("Approve.")
		if decision == "" {
			return nil
		}
		return client.ReplyPermission(context.Background(), req.SessionID, req.ID, decision)
	}
	if err := client.ListenWithPermissions(context.Background(), "sess-1", nil, onPermission); err != nil {
		t.Fatalf("listen: %v", err)
	}
	if len(asked) != 1 || asked[0].ID != "per_1" || asked[0].Permission != "bash" || len(asked[0].Patterns) != 1 {
		t.Fatalf("permission events = %+v", asked)
	}
	if replyPath != "/session/sess-1/permissions/per_1" || !strings.Contains(replyBody, `"response":"once"`) {
		t.Fatalf("reply path=%q body=%q", replyPath, replyBody)
	}
}

func TestDecisionFromSpeechIsExplicitOnly(t *testing.T) {
	cases := map[string]string{
		"approve.": "once",
		"yes":      "once",
		"Allow!":   "once",
		"deny":     "reject",
		"NO":       "reject",
		"maybe":    "",
		"":         "",
	}
	for spoken, want := range cases {
		if got := DecisionFromSpeech(spoken); got != want {
			t.Errorf("DecisionFromSpeech(%q) = %q, want %q", spoken, got, want)
		}
	}
}

func TestReplyPermissionRejectsBroadAndUnknownResponses(t *testing.T) {
	client := NewClient(Config{BaseURL: "http://127.0.0.1"})
	if err := client.ReplyPermission(context.Background(), "s", "p", "always"); err == nil {
		t.Fatal("expected 'always' to be rejected")
	}
	if err := client.ReplyPermission(context.Background(), "s", "p", "unknown"); err == nil {
		t.Fatal("expected unknown response to be rejected")
	}
}

func TestAnnouncePermissionSpeaksTheQuestion(t *testing.T) {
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
	if err := AnnouncePermission(cfg, PermissionRequest{ID: "per_1", Permission: "bash"}); err != nil {
		t.Fatalf("announce: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read played audio: %v", err)
	}
	for _, want := range []string{"asking permission to bash", "approve or deny"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("announcement %q does not contain %q", data, want)
		}
	}
}
