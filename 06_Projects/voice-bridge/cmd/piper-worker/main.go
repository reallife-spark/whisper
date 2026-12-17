// Command piper-worker serves warm Piper synthesis on loopback by default.
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/reallife-spark/whisper/voice-bridge/internal/piperworker"
)

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	home, _ := os.UserHomeDir()
	cfg := piperworker.Config{
		PiperBin:   envOr("PIPER_BIN", "piper"),
		PiperModel: envOr("PIPER_MODEL", home+"/.local/share/piper-voices/en_US-ryan-high.onnx"),
	}
	addr := envOr("PIPER_ADDR", "127.0.0.1:8790")
	server := &http.Server{
		Addr:              addr,
		Handler:           piperworker.New(cfg),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("piper worker listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}
