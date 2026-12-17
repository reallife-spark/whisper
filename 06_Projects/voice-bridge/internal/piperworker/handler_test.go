package piperworker

import (
	"bytes"
	"encoding/json"
	"io"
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
		t.Fatalf("write stub %s: %v", path, err)
	}
}

func TestSynthesizeSanitizesTextAndReturnsPCM(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "piper-input.txt")
	writeStub(t, filepath.Join(dir, "piper"), "#!/bin/sh\ncat > \"$OUT\"\nprintf 'pcm-from-worker'\n")
	t.Setenv("OUT", inputPath)

	server := httptest.NewServer(New(Config{
		PiperBin:   filepath.Join(dir, "piper"),
		PiperModel: "voice.onnx",
	}))
	defer server.Close()

	payload, err := json.Marshal(map[string]string{"text": "### Title\n**bold**\n```go\nsecret-code\n```"})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	resp, err := http.Post(server.URL+"/synthesize", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "pcm-from-worker" {
		t.Fatalf("status=%d body=%q", resp.StatusCode, string(body))
	}
	if got := resp.Header.Get("Content-Type"); got != "audio/raw" {
		t.Errorf("content type = %q, want audio/raw", got)
	}
	input, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("read piper input: %v", err)
	}
	for _, want := range []string{"Title", "bold", "Code block omitted."} {
		if !strings.Contains(string(input), want) {
			t.Errorf("piper input %q does not contain %q", input, want)
		}
	}
	for _, unwanted := range []string{"secret-code", "```", "**", "###"} {
		if strings.Contains(string(input), unwanted) {
			t.Errorf("piper input %q still contains %q", input, unwanted)
		}
	}
}

func TestHealthzAndInvalidRequests(t *testing.T) {
	server := httptest.NewServer(New(Config{PiperBin: "/bin/echo", PiperModel: "voice.onnx"}))
	defer server.Close()

	resp, err := http.Get(server.URL + "/healthz")
	if err != nil {
		t.Fatalf("healthz: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("healthz status=%d body=%q", resp.StatusCode, body)
	}

	bad, err := http.Post(server.URL+"/synthesize", "application/json", strings.NewReader("not-json"))
	if err != nil {
		t.Fatalf("bad post: %v", err)
	}
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Errorf("bad JSON status = %d, want 400", bad.StatusCode)
	}

	method, err := http.Get(server.URL + "/synthesize")
	if err != nil {
		t.Fatalf("get synthesize: %v", err)
	}
	method.Body.Close()
	if method.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /synthesize status = %d, want 405", method.StatusCode)
	}
}
