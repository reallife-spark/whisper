// Command pocket-ingest downloads Pocket recordings and transcribes them
// locally with whisper-cli. It is the audio-to-text seam that lets a Pocket
// device feed the same voice pipeline as the push-to-talk bridge.
//
//	whisper-pocket --out /tmp/turns.json
//	whisper-pocket --all --keep-audio --no-translate
//
// Output is a JSON array of turns. The ingest never talks to the chat agent
// itself: Home's note writer (or any other consumer) decides what happens next.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// secret reads a value from the environment first, then from the cluster
// secrets file. It never logs the value.
func secret(name string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	raw, err := os.ReadFile("/etc/aegis/secrets.env")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if found && key == name {
			return strings.Trim(value, `"'`)
		}
	}
	return ""
}

func main() {
	home, _ := os.UserHomeDir()
	cacheDefault := filepath.Join(home, ".cache", "whisper-pocket")
	whisperDefault := "whisper-cli"
	if local := filepath.Join(home, ".local", "bin", "whisper-cli"); fileExists(local) {
		whisperDefault = local
	}

	apiBase := flag.String("api-base", envOr("POCKET_API_BASE", defaultAPIBase), "Pocket Public API base URL")
	whisperBin := flag.String("whisper", envOr("WHISPER_BIN", whisperDefault), "whisper-cli binary")
	model := flag.String("model", envOr("WHISPER_MODEL", filepath.Join(home, ".local/share/whisper-cpp/ggml-large-v3-turbo-q5_0.bin")), "ggml whisper model")
	cache := flag.String("cache", envOr("POCKET_CACHE", cacheDefault), "audio cache directory")
	statePath := flag.String("state", envOr("POCKET_STATE", filepath.Join(cacheDefault, "state.json")), "ingest state file")
	outPath := flag.String("out", "", "write the JSON result to this file instead of stdout")
	all := flag.Bool("all", false, "ignore the last sync date")
	limit := flag.Int("limit", 0, "maximum recordings to process")
	translate := flag.Bool("translate", envOr("POCKET_TRANSLATE", "true") != "false", "use whisper-cli --translate (any language to English)")
	keepAudio := flag.Bool("keep-audio", false, "keep downloaded MP3 files")
	timeout := flag.Duration("timeout", 30*time.Minute, "overall ingest timeout")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	cfg := Config{
		APIBase:      *apiBase,
		APIKey:       secret("POCKET_API_KEY"),
		WhisperBin:   *whisperBin,
		WhisperModel: *model,
		CacheDir:     *cache,
		StatePath:    *statePath,
		Translate:    *translate,
		KeepAudio:    *keepAudio,
		All:          *all,
		Limit:        *limit,
	}
	results, err := Run(ctx, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "whisper-pocket:", err)
		os.Exit(1)
	}
	raw, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "whisper-pocket:", err)
		os.Exit(1)
	}
	raw = append(raw, '\n')
	if *outPath != "" {
		if err := os.WriteFile(*outPath, raw, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "whisper-pocket:", err)
			os.Exit(1)
		}
	} else {
		os.Stdout.Write(raw)
	}
	failed := 0
	for _, result := range results {
		if result.Error != "" {
			failed++
		}
	}
	fmt.Fprintf(os.Stderr, "whisper-pocket: %d turn(s), %d failed\n", len(results), failed)
}
