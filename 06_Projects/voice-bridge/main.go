package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func configFromEnv() Config {
	home, _ := os.UserHomeDir()
	var wakeDuration time.Duration
	if raw := os.Getenv("VOICE_WAKE_DURATION"); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil {
			wakeDuration = parsed
		} else {
			log.Printf("invalid VOICE_WAKE_DURATION %q: %v", raw, err)
		}
	}
	var hotkeyCode uint16 = 97 // KEY_RIGHTCTRL
	if raw := os.Getenv("VOICE_HOTKEY_CODE"); raw != "" {
		var parsed uint16
		if _, err := fmt.Sscanf(raw, "%d", &parsed); err == nil {
			hotkeyCode = parsed
		} else {
			log.Printf("invalid VOICE_HOTKEY_CODE %q: %v", raw, err)
		}
	}
	return Config{
		BaseURL:      envOr("OPENCODE_BASE_URL", "http://127.0.0.1:4096"),
		Username:     envOr("OPENCODE_SERVER_USERNAME", "opencode"),
		Password:     os.Getenv("OPENCODE_SERVER_PASSWORD"),
		WhisperBin:   envOr("WHISPER_BIN", "whisper-cli"),
		WhisperModel: envOr("WHISPER_MODEL", filepath.Join(home, ".local/share/whisper-cpp/ggml-large-v3-turbo-q5_0.bin")),
		PiperBin:     envOr("PIPER_BIN", "piper"),
		PiperModel:   envOr("PIPER_MODEL", filepath.Join(home, ".local/share/piper-voices/en_US-ryan-high.onnx")),
		PiperURL:     os.Getenv("PIPER_URL"),
		PlayerBin:    envOr("PLAYER_BIN", "aplay"),
		Handsfree: HandsfreeFlags{
			WakeWord:       os.Getenv("VOICE_WAKE_WORD"),
			WakeDuration:   wakeDuration,
			HotkeyDevice:   os.Getenv("VOICE_HOTKEY_DEVICE"),
			HotkeyCode:     hotkeyCode,
			SpokenApproval: os.Getenv("VOICE_SPOKEN_APPROVAL") == "true",
		},
	}
}

// readTurnSignals drains stdin once so both start and stop edges share one
// reader. Triggers from wake word or hotkey arrive on the same channel.
func readTurnSignals(ctx context.Context, reader *bufio.Reader) (<-chan struct{}, <-chan error) {
	enters := make(chan struct{}, 1)
	errs := make(chan error, 1)
	go func() {
		for {
			if _, err := reader.ReadString('\n'); err != nil {
				select {
				case errs <- err:
				case <-ctx.Done():
				}
				return
			}
			select {
			case enters <- struct{}{}:
			case <-ctx.Done():
				return
			}
		}
	}()
	return enters, errs
}

// waitForSignal waits for Enter or any enabled hands-free trigger. Both turn
// edges use it so Start, Stop and Abort take the same path.
func waitForSignal(ctx context.Context, enters <-chan struct{}, errs <-chan error, triggers <-chan struct{}) bool {
	select {
	case <-enters:
		return true
	case <-triggers:
		return true
	case err := <-errs:
		log.Printf("input closed: %v", err)
		return false
	case <-ctx.Done():
		return false
	}
}

func startTriggers(ctx context.Context, cfg Config, triggers chan<- struct{}) {
	fire := func() {
		select {
		case triggers <- struct{}{}:
		default:
		}
	}
	if cfg.Handsfree.WakeWord != "" {
		go func() {
			err := ListenForWakeWord(ctx, cfg, cfg.Handsfree.WakeWord, cfg.Handsfree.WakeDuration, func() error {
				fire()
				return nil
			})
			if err != nil && ctx.Err() == nil {
				log.Printf("wake word listener stopped: %v", err)
			}
		}()
	}
	if cfg.Handsfree.HotkeyDevice != "" {
		go func() {
			hotkey, err := OpenHotkey(cfg.Handsfree.HotkeyDevice, cfg.Handsfree.HotkeyCode)
			if err != nil {
				log.Printf("hotkey unavailable: %v", err)
				return
			}
			defer hotkey.Close()
			for ctx.Err() == nil {
				if err := hotkey.Wait(ctx); err != nil {
					if ctx.Err() == nil {
						log.Printf("hotkey read failed: %v", err)
					}
					return
				}
				fire()
			}
		}()
	}
}

func permissionCallback(ctx context.Context, cfg Config, client *Client) func(PermissionRequest) error {
	return func(req PermissionRequest) error {
		if !cfg.Handsfree.SpokenApproval {
			log.Printf("permission %s is pending; spoken approval is disabled", req.ID)
			return nil
		}
		if err := AnnouncePermission(cfg, req); err != nil {
			return err
		}
		answer, err := ListenSpokenDecision(ctx, cfg, 3*time.Second)
		if err != nil {
			return err
		}
		decision := DecisionFromSpeech(answer)
		if decision == "" {
			log.Printf("permission %s: unrecognised answer %q; leaving request pending", req.ID, answer)
			return nil
		}
		return client.ReplyPermission(ctx, req.SessionID, req.ID, decision)
	}
}

func main() {
	cfg := configFromEnv()
	ctx := context.Background()
	client := NewClient(cfg)

	sessionID, err := client.CreateSession(ctx)
	if err != nil {
		log.Fatalf("create session: %v", err)
	}
	fmt.Printf("Attached to OpenCode session: %s\n", sessionID)

	triggers := make(chan struct{}, 1)
	startTriggers(ctx, cfg, triggers)
	go func() {
		onPermission := permissionCallback(ctx, cfg, client)
		if err := client.ListenWithPermissions(ctx, sessionID, func(text string) error {
			return Speak(cfg, text)
		}, onPermission); err != nil {
			log.Printf("event stream stopped: %v", err)
		}
	}()

	wavPath := filepath.Join(os.TempDir(), "opencode_ptt.wav")
	input := NewSpeechInput(cfg, wavPath, DefaultPermissionProbe(cfg))
	defer input.Close()
	go func() {
		for event := range input.Events() {
			switch {
			case event.Type == SpeechErrorEvent && event.Err != nil:
				log.Printf("speech error: %v", event.Err)
			case event.Type == SpeechEndEvent && event.Reason != "":
				log.Printf("speech ended: %s", event.Reason)
			}
		}
	}()

	reader := bufio.NewReader(os.Stdin)
	enters, errs := readTurnSignals(ctx, reader)
	for {
		fmt.Print("\nPress [ENTER] to start recording...")
		if !waitForSignal(ctx, enters, errs, triggers) {
			return
		}
		if err := input.Start(ctx); err != nil {
			fmt.Printf("speech start error: %v\n", err)
			continue
		}

		fmt.Print("Recording... Press [ENTER] to stop and send.")
		if !waitForSignal(ctx, enters, errs, triggers) {
			input.Abort()
			return
		}
		transcript, err := input.Stop()
		if err != nil {
			fmt.Printf("capture error: %v\n", err)
			continue
		}
		if transcript == "" {
			fmt.Println("transcription failed or empty")
			continue
		}
		fmt.Printf(">> You: %s\n", transcript)
		if err := client.SendPromptAsync(ctx, sessionID, transcript); err != nil {
			fmt.Printf("prompt error: %v\n", err)
		}
	}
}
