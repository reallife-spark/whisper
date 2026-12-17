package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/reallife-spark/whisper/voice-bridge/internal/speech"
)

// Config carries the local binaries and the opencode serve endpoint.
type Config struct {
	BaseURL      string
	Username     string
	Password     string
	WhisperBin   string
	WhisperModel string
	PiperBin     string
	PiperModel   string
	PiperURL     string
	PlayerBin    string
	Handsfree    HandsfreeFlags
}

// Client talks to the installed opencode serve API.
type Client struct {
	Config Config
	HTTP   *http.Client
}

// NewClient returns a client with a default HTTP transport.
func NewClient(cfg Config) *Client {
	return &Client{Config: cfg, HTTP: http.DefaultClient}
}

func (c *Client) do(req *http.Request) (*http.Response, error) {
	if c.Config.Password != "" {
		user := c.Config.Username
		if user == "" {
			user = "opencode"
		}
		req.SetBasicAuth(user, c.Config.Password)
	}
	return c.HTTP.Do(req)
}

// CreateSession creates a new session and returns its id.
func (c *Client) CreateSession(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Config.BaseURL+"/session", strings.NewReader(`{}`))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("create session: HTTP %d: %s", resp.StatusCode, string(body))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("create session: empty id")
	}
	return out.ID, nil
}

// SendPromptAsync submits one user turn and returns once the server accepts it.
func (c *Client) SendPromptAsync(ctx context.Context, sessionID, text string) error {
	payload, err := json.Marshal(map[string]any{
		"parts": []map[string]string{{"type": "text", "text": text}},
	})
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("%s/session/%s/prompt_async", c.Config.BaseURL, url.PathEscape(sessionID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("prompt async: HTTP %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

type streamEvent struct {
	Type       string         `json:"type"`
	Properties map[string]any `json:"properties"`
}

// speechGate applies the shared spoken-output contract to an SSE stream: only
// a text-bearing busy -> idle transition speaks, and an abort or error marks
// that turn unspeakable. Stale text cannot leak into a later idle event.
type speechGate struct {
	busy        bool
	unspeakable bool
	latest      string
}

func (g *speechGate) observe(event streamEvent, sessionID string) (string, bool) {
	switch event.Type {
	case "message.part.updated":
		if !g.busy || g.unspeakable {
			return "", false
		}
		part, ok := event.Properties["part"].(map[string]any)
		if !ok || part["type"] != "text" {
			return "", false
		}
		if text, ok := part["text"].(string); ok {
			g.latest = text
		}
	case "session.status":
		id, _ := event.Properties["sessionID"].(string)
		if id != sessionID {
			return "", false
		}
		status, _ := event.Properties["status"].(map[string]any)
		kind, _ := status["type"].(string)
		switch kind {
		case "busy":
			g.busy, g.unspeakable, g.latest = true, false, ""
		case "idle":
			text := g.latest
			busy, unspeakable := g.busy, g.unspeakable
			g.busy, g.latest, g.unspeakable = false, "", false
			if busy && !unspeakable && text != "" {
				return Sanitize(text), true
			}
		case "error", "aborted", "retry":
			g.busy, g.unspeakable, g.latest = false, true, ""
		}
	case "session.error", "session.aborted":
		id, _ := event.Properties["sessionID"].(string)
		if id == sessionID {
			g.busy, g.unspeakable, g.latest = false, true, ""
		}
	}
	return "", false
}

// Listen watches the SSE event stream and calls onSpeech on a genuine
// busy -> idle completion with assistant text. Aborted and errored turns stay
// silent, matching the browser and mobile surfaces.
func (c *Client) Listen(ctx context.Context, sessionID string, onSpeech func(string) error) error {
	return c.ListenWithPermissions(ctx, sessionID, onSpeech, nil)
}

// ListenWithPermissions also forwards permission.asked events. A nil callback
// leaves permission requests pending; the bridge never answers implicitly.
func (c *Client) ListenWithPermissions(ctx context.Context, sessionID string, onSpeech func(string) error, onPermission func(PermissionRequest) error) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Config.BaseURL+"/event", nil)
	if err != nil {
		return err
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("event stream: HTTP %d: %s", resp.StatusCode, string(body))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	gate := speechGate{}
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var event streamEvent
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
			continue
		}
		if spoken, ok := gate.observe(event, sessionID); ok && spoken != "" {
			if err := onSpeech(spoken); err != nil {
				return err
			}
		}
		switch event.Type {
		case "permission.asked":
			if onPermission == nil {
				continue
			}
			permission, ok := permissionFrom(event.Properties)
			if !ok || (permission.SessionID != "" && permission.SessionID != sessionID) {
				continue
			}
			if err := onPermission(permission); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

// Sanitize removes fenced code and markdown decoration before synthesis.
func Sanitize(md string) string { return speech.Sanitize(md) }

// Capture records a staged push-to-talk clip until stop is closed.
func Capture(stop <-chan struct{}, wavPath string) error {
	cmd := exec.Command("sox", "-d", "-r", "16000", "-c", "1", "-b", "16", wavPath)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	<-stop
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		_ = cmd.Process.Kill()
	}
	err := cmd.Wait()
	if exitErr, ok := err.(*exec.ExitError); ok {
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() && status.Signal() == os.Interrupt {
			return nil
		}
	}
	return err
}

// Transcribe runs a local whisper.cpp binary on the recorded clip.
func Transcribe(bin, model, wavPath string) (string, error) {
	out, err := exec.Command(bin, "-m", model, "-f", wavPath, "--no-timestamps", "-nt").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// synthesizeRemote asks a warm Piper worker for raw PCM.
func synthesizeRemote(baseURL, text string) ([]byte, error) {
	payload, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/synthesize"
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("piper worker: HTTP %d: %s", resp.StatusCode, string(body))
	}
	return io.ReadAll(io.LimitReader(resp.Body, 32<<20))
}

// Synthesize prefers the warm worker when configured and falls back to a
// fresh local Piper process when the worker is absent or fails.
func Synthesize(cfg Config, text string) ([]byte, error) {
	if cfg.PiperURL != "" {
		pcm, err := synthesizeRemote(cfg.PiperURL, text)
		if err == nil {
			return pcm, nil
		}
		fmt.Fprintf(os.Stderr, "piper worker unavailable (%v); using local piper\n", err)
	}
	piper := exec.Command(cfg.PiperBin, "--model", cfg.PiperModel, "--output_raw")
	piper.Stdin = strings.NewReader(text)
	return piper.Output()
}

// Speak synthesizes text and optionally plays the raw PCM.
func Speak(cfg Config, text string) error {
	pcm, err := Synthesize(cfg, text)
	if err != nil {
		return err
	}
	if cfg.PlayerBin == "" {
		return nil
	}
	player := exec.Command(cfg.PlayerBin, "-r", "22050", "-f", "S16_LE", "-t", "raw", "-")
	player.Stdin = bytes.NewReader(pcm)
	return player.Run()
}
