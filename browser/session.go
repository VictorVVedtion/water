package browser

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Session holds the state of a running browser session.
type Session struct {
	PID         int       `json:"pid"`
	DebugURL    string    `json:"debug_url"`
	HTTPURL     string    `json:"http_url"`
	TargetID    string    `json:"target_id"`
	PageURL     string    `json:"page_url"`
	UserDataDir string    `json:"user_data_dir"`
	CreatedAt   time.Time `json:"created_at"`
}

// SessionDir returns the directory for session files.
func SessionDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".water")
}

// SessionPath returns the path to the session file.
func SessionPath() string {
	return filepath.Join(SessionDir(), "session.json")
}

// SaveSession writes session state to disk.
func SaveSession(s *Session) error {
	dir := SessionDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating session dir: %w", err)
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling session: %w", err)
	}

	return os.WriteFile(SessionPath(), data, 0o644)
}

// LoadSession reads session state from disk.
func LoadSession() (*Session, error) {
	data, err := os.ReadFile(SessionPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("no active session. Run 'water open <url>' first")
		}
		return nil, fmt.Errorf("reading session: %w", err)
	}

	var s Session
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parsing session: %w", err)
	}

	// Verify Chrome is still running
	if !IsRunning(s.PID) {
		_ = DeleteSession()
		return nil, fmt.Errorf("chrome process (PID %d) is no longer running. Run 'water open <url>' again", s.PID)
	}

	return &s, nil
}

// DeleteSession removes the session file.
func DeleteSession() error {
	return os.Remove(SessionPath())
}

// HasSession returns true if a session file exists.
func HasSession() bool {
	_, err := os.Stat(SessionPath())
	return err == nil
}
