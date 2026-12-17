// Package piperworker exposes a warm Piper synthesis service.
package piperworker

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"

	"github.com/reallife-spark/whisper/voice-bridge/internal/speech"
)

// Config identifies the local Piper binary and voice model.
type Config struct {
	PiperBin   string
	PiperModel string
}

// Handler serves POST /synthesize and GET /healthz.
type Handler struct {
	Config Config
}

// New returns a handler for the given Piper configuration.
func New(cfg Config) http.Handler { return &Handler{Config: cfg} }

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/healthz":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "ok")
	case "/synthesize":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			http.Error(w, "invalid JSON body", http.StatusBadRequest)
			return
		}
		text := speech.Sanitize(req.Text)
		if text == "" {
			http.Error(w, "empty text", http.StatusBadRequest)
			return
		}
		cmd := exec.CommandContext(r.Context(), h.Config.PiperBin, "--model", h.Config.PiperModel, "--output_raw")
		cmd.Stdin = strings.NewReader(text)
		pcm, err := cmd.Output()
		if err != nil {
			http.Error(w, fmt.Sprintf("synthesis failed: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "audio/raw")
		w.Header().Set("Content-Length", fmt.Sprint(len(pcm)))
		_, _ = w.Write(pcm)
	default:
		http.NotFound(w, r)
	}
}
