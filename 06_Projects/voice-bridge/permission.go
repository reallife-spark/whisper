package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
)

// PermissionRequest is the subset of a permission.asked event the bridge uses.
type PermissionRequest struct {
	ID         string
	SessionID  string
	Permission string
	Patterns   []string
}

func permissionFrom(props map[string]any) (PermissionRequest, bool) {
	id, _ := props["id"].(string)
	permission, _ := props["permission"].(string)
	if id == "" || permission == "" {
		return PermissionRequest{}, false
	}
	req := PermissionRequest{ID: id, Permission: permission}
	req.SessionID, _ = props["sessionID"].(string)
	if patterns, ok := props["patterns"].([]any); ok {
		for _, pattern := range patterns {
			if text, ok := pattern.(string); ok {
				req.Patterns = append(req.Patterns, text)
			}
		}
	}
	return req, true
}

// ReplyPermission answers a pending request. Only "once" and "reject" are
// accepted: the bridge never broadens an approval to "always" by itself.
func (c *Client) ReplyPermission(ctx context.Context, sessionID, requestID, response string) error {
	if response != "once" && response != "reject" {
		return fmt.Errorf("unsupported permission response %q", response)
	}
	payload, err := json.Marshal(map[string]string{"response": response})
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("%s/session/%s/permissions/%s", c.Config.BaseURL,
		url.PathEscape(sessionID), url.PathEscape(requestID))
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
		return fmt.Errorf("permission reply: HTTP %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

// DecisionFromSpeech maps an explicit spoken answer to a permission reply.
// Anything unrecognised returns an empty string: no implicit approval.
func DecisionFromSpeech(spoken string) string {
	answer := strings.Trim(strings.ToLower(strings.TrimSpace(spoken)), " .!?")
	switch answer {
	case "approve", "allow", "yes":
		return "once"
	case "deny", "reject", "no":
		return "reject"
	default:
		return ""
	}
}

// AnnouncePermission speaks the permission question before any answer is taken.
func AnnouncePermission(cfg Config, req PermissionRequest) error {
	message := fmt.Sprintf("OpenCode is asking permission to %s. Say approve or deny.", req.Permission)
	pcm, err := Synthesize(cfg, message)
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
