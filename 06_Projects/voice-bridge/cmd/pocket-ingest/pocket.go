package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const defaultAPIBase = "https://public.heypocketai.com/api/v1/public"

// Config is the Pocket ingest configuration. Every field is overridable so the
// tests never touch the real API, cache or whisper model.
type Config struct {
	APIBase      string
	APIKey       string
	WhisperBin   string
	WhisperModel string
	CacheDir     string
	StatePath    string
	Translate    bool
	KeepAudio    bool
	All          bool
	Limit        int
	HTTP         *http.Client
}

// Result is one recording after local transcription. JSON tags are the
// contract consumed by Home's note writer.
type Result struct {
	PocketID          string  `json:"pocket_id"`
	Title             string  `json:"title"`
	Recorded          string  `json:"recorded"`
	Duration          float64 `json:"duration"`
	Language          string  `json:"language,omitempty"`
	PocketTranscript  string  `json:"pocket_transcript,omitempty"`
	PocketSummary     string  `json:"pocket_summary,omitempty"`
	WhisperText       string  `json:"whisper_text,omitempty"`
	WhisperTranslated bool    `json:"whisper_translated"`
	AudioFile         string  `json:"audio_file,omitempty"`
	Error             string  `json:"error,omitempty"`
}

type recordingSummary struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	RecordingAt string   `json:"recording_at"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
	Duration    float64  `json:"duration"`
	Language    *string  `json:"language"`
	Tags        []string `json:"tags"`
}

type listResponse struct {
	Success    bool               `json:"success"`
	Data       []recordingSummary `json:"data"`
	Pagination struct {
		Total      int `json:"total"`
		TotalPages int `json:"total_pages"`
	} `json:"pagination"`
}

type detailResponse struct {
	Success bool `json:"success"`
	Data    struct {
		ID          string  `json:"id"`
		Title       string  `json:"title"`
		RecordingAt string  `json:"recording_at"`
		CreatedAt   string  `json:"created_at"`
		UpdatedAt   string  `json:"updated_at"`
		Duration    float64 `json:"duration"`
		Language    *string `json:"language"`
		Transcript  struct {
			Text     string `json:"text"`
			Segments []struct {
				Start   float64 `json:"start"`
				Speaker string  `json:"speaker"`
				Text    string  `json:"text"`
			} `json:"segments"`
		} `json:"transcript"`
		Summarizations map[string]struct {
			ProcessingStatus string `json:"processingStatus"`
			V2               struct {
				Summary struct {
					Markdown string `json:"markdown"`
				} `json:"summary"`
			} `json:"v2"`
		} `json:"summarizations"`
	} `json:"data"`
}

type audioResponse struct {
	Success bool `json:"success"`
	Data    struct {
		SignedURL string `json:"signed_url"`
	} `json:"data"`
}

type state struct {
	LastSync string            `json:"last_sync"`
	Done     map[string]string `json:"done"`
}

// Client is the minimal Pocket Public API surface this ingest needs.
type Client struct {
	Base string
	Key  string
	HTTP *http.Client
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("%s: HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) List(ctx context.Context, since string) ([]recordingSummary, error) {
	var all []recordingSummary
	for page := 1; ; page++ {
		query := url.Values{"limit": {"50"}, "page": {fmt.Sprint(page)}}
		if since != "" {
			query.Set("start_date", since)
		}
		var out listResponse
		if err := c.get(ctx, "/recordings?"+query.Encode(), &out); err != nil {
			return nil, err
		}
		all = append(all, out.Data...)
		if page >= out.Pagination.TotalPages || out.Pagination.TotalPages == 0 {
			return all, nil
		}
	}
}

func (c *Client) Detail(ctx context.Context, id string) (*detailResponse, error) {
	var out detailResponse
	path := "/recordings/" + url.PathEscape(id) + "?include_transcript=true&include_summarizations=true"
	if err := c.get(ctx, path, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) AudioURL(ctx context.Context, id string) (string, error) {
	var out audioResponse
	if err := c.get(ctx, "/recordings/"+url.PathEscape(id)+"/audio-url", &out); err != nil {
		return "", err
	}
	if out.Data.SignedURL == "" {
		return "", errors.New("audio-url: empty signed URL")
	}
	return out.Data.SignedURL, nil
}

func (c *Client) Download(ctx context.Context, signedURL, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, signedURL, nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".part"
	file, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(file, io.LimitReader(resp.Body, 512<<20)); err != nil {
		file.Close()
		os.Remove(tmp)
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}

// Transcribe runs whisper-cli over one audio file and returns its plain text
// output. With translate=true whisper-cli's `--translate` task converts any
// source language to English; otherwise it transcribes in the source language.
func Transcribe(ctx context.Context, bin, model, audio, workDir string, translate bool) (string, error) {
	base := filepath.Join(workDir, strings.TrimSuffix(filepath.Base(audio), filepath.Ext(audio)))
	args := []string{"-m", model, "-f", audio, "-otxt", "-of", base, "-np", "-l", "auto"}
	if translate {
		args = append(args, "-tr")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		tail := stderr.String()
		if len(tail) > 400 {
			tail = tail[len(tail)-400:]
		}
		return "", fmt.Errorf("whisper-cli: %w: %s", err, strings.TrimSpace(tail))
	}
	raw, err := os.ReadFile(base + ".txt")
	if err != nil {
		return "", fmt.Errorf("whisper-cli wrote no transcript: %w", err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func loadState(path string) state {
	if raw, err := os.ReadFile(path); err == nil {
		var out state
		if json.Unmarshal(raw, &out) == nil {
			if out.Done == nil {
				out.Done = map[string]string{}
			}
			return out
		}
	}
	return state{Done: map[string]string{}}
}

func saveState(path string, value state) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func summaryMarkdown(detail *detailResponse) string {
	for _, item := range detail.Data.Summarizations {
		if item.ProcessingStatus != "completed" {
			continue
		}
		if markdown := strings.TrimSpace(item.V2.Summary.Markdown); markdown != "" {
			return markdown
		}
	}
	return ""
}

// Run ingests every new recording. A failing recording is reported in its
// Result.Error and left unmarked, so the next run retries it.
func Run(ctx context.Context, cfg Config) ([]Result, error) {
	if cfg.APIKey == "" {
		return nil, errors.New("POCKET_API_KEY is not set")
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 5 * time.Minute}
	}
	if cfg.APIBase == "" {
		cfg.APIBase = defaultAPIBase
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = filepath.Join(os.TempDir(), "whisper-pocket")
	}
	if cfg.StatePath == "" {
		cfg.StatePath = filepath.Join(cfg.CacheDir, "state.json")
	}
	client := &Client{Base: cfg.APIBase, Key: cfg.APIKey, HTTP: cfg.HTTP}
	current := loadState(cfg.StatePath)
	since := ""
	if !cfg.All && len(current.LastSync) >= 10 {
		since = current.LastSync[:10]
	}

	list, err := client.List(ctx, since)
	if err != nil {
		return nil, err
	}
	results := make([]Result, 0, len(list))
	for _, item := range list {
		if cfg.Limit > 0 && len(results) >= cfg.Limit {
			break
		}
		if current.Done[item.ID] == item.UpdatedAt {
			continue
		}
		result := Result{
			PocketID: item.ID,
			Title:    item.Title,
			Recorded: firstNonEmpty(item.RecordingAt, item.CreatedAt),
			Duration: item.Duration,
		}
		if item.Language != nil {
			result.Language = *item.Language
		}
		detail, err := client.Detail(ctx, item.ID)
		if err != nil {
			result.Error = err.Error()
			results = append(results, result)
			continue
		}
		result.Title = firstNonEmpty(detail.Data.Title, result.Title)
		result.Recorded = firstNonEmpty(detail.Data.RecordingAt, result.Recorded)
		result.Duration = detail.Data.Duration
		result.PocketTranscript = strings.TrimSpace(detail.Data.Transcript.Text)
		result.PocketSummary = summaryMarkdown(detail)
		if detail.Data.Language != nil {
			result.Language = *detail.Data.Language
		}
		if result.PocketTranscript == "" && len(detail.Data.Transcript.Segments) > 0 {
			var lines []string
			for _, segment := range detail.Data.Transcript.Segments {
				if text := strings.TrimSpace(segment.Text); text != "" {
					lines = append(lines, text)
				}
			}
			result.PocketTranscript = strings.Join(lines, " ")
		}

		signed, err := client.AudioURL(ctx, item.ID)
		if err != nil {
			result.Error = err.Error()
			results = append(results, result)
			continue
		}
		audio := filepath.Join(cfg.CacheDir, item.ID+".mp3")
		if _, err := os.Stat(audio); err != nil {
			if err := client.Download(ctx, signed, audio); err != nil {
				result.Error = err.Error()
				results = append(results, result)
				continue
			}
		}
		result.AudioFile = audio
		text, err := Transcribe(ctx, cfg.WhisperBin, cfg.WhisperModel, audio, cfg.CacheDir, cfg.Translate)
		if err != nil {
			result.Error = err.Error()
			results = append(results, result)
			continue
		}
		result.WhisperText = text
		if !hasSpeech(text) {
			// whisper-cli returns dots for music/silence; treat it as no speech.
			result.WhisperText = ""
		}
		result.WhisperTranslated = cfg.Translate && result.WhisperText != ""
		results = append(results, result)
		current.Done[item.ID] = item.UpdatedAt
		if !cfg.KeepAudio {
			os.Remove(audio)
			result.AudioFile = ""
		}
	}
	current.LastSync = time.Now().UTC().Format(time.RFC3339)
	if err := saveState(cfg.StatePath, current); err != nil {
		return results, err
	}
	return results, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// hasSpeech reports whether a whisper transcript contains any letter or digit.
// A music-only or silent clip transcribes to punctuation such as "..." and
// must not be stored as a transcript.
func hasSpeech(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}
