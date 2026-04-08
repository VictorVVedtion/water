package browser

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// DefaultFlags returns the Chrome flags for headless automation.
func DefaultFlags() []string {
	return []string{
		"--headless=new",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-client-side-phishing-detection",
		"--disable-default-apps",
		"--disable-extensions",
		"--disable-hang-monitor",
		"--disable-popup-blocking",
		"--disable-prompt-on-repost",
		"--disable-sync",
		"--disable-translate",
		"--metrics-recording-only",
		"--no-sandbox",
		"--safebrowsing-disable-auto-update",
	}
}

// FindChrome locates the Chrome/Chromium binary on the system.
func FindChrome() (string, error) {
	var candidates []string

	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	case "linux":
		candidates = []string{
			"google-chrome",
			"google-chrome-stable",
			"chromium",
			"chromium-browser",
			"/usr/bin/google-chrome",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/snap/bin/chromium",
		}
	case "windows":
		localAppData := os.Getenv("LOCALAPPDATA")
		programFiles := os.Getenv("PROGRAMFILES")
		programFilesX86 := os.Getenv("PROGRAMFILES(X86)")
		candidates = []string{
			localAppData + `\Google\Chrome\Application\chrome.exe`,
			programFiles + `\Google\Chrome\Application\chrome.exe`,
			programFilesX86 + `\Google\Chrome\Application\chrome.exe`,
		}
	}

	// Check CHROME_PATH env var first
	if p := os.Getenv("CHROME_PATH"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	for _, c := range candidates {
		if path, err := exec.LookPath(c); err == nil {
			return path, nil
		}
		if _, err := os.Stat(c); err == nil {
			return c, nil
		}
	}

	return "", fmt.Errorf("chrome not found. Set CHROME_PATH or install Chrome/Chromium")
}

// Launch starts a headless Chrome process and returns the debugging URL.
func Launch(port int) (*ChromeProcess, error) {
	chromePath, err := FindChrome()
	if err != nil {
		return nil, err
	}

	if port == 0 {
		port = 0 // let Chrome pick
	}

	userDataDir, err := os.MkdirTemp("", "water-chrome-*")
	if err != nil {
		return nil, fmt.Errorf("creating temp dir: %w", err)
	}

	flags := DefaultFlags()
	flags = append(flags,
		fmt.Sprintf("--remote-debugging-port=%d", port),
		fmt.Sprintf("--user-data-dir=%s", userDataDir),
		"about:blank",
	)

	cmd := exec.Command(chromePath, flags...)
	cmd.Stdout = nil

	// Detach Chrome so it survives after water exits
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	// Chrome outputs the debugging URL to stderr
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("creating stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting chrome: %w", err)
	}

	// Release the process so it's not killed when we exit
	go cmd.Wait()

	// Read stderr to find the DevTools URL
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	debugURL, err := parseDebugURL(ctx, stderrPipe)
	if err != nil {
		_ = cmd.Process.Kill()
		return nil, fmt.Errorf("getting debug URL: %w", err)
	}

	return &ChromeProcess{
		Cmd:         cmd,
		PID:         cmd.Process.Pid,
		DebugURL:    debugURL,
		UserDataDir: userDataDir,
	}, nil
}

// ChromeProcess holds a running Chrome instance.
type ChromeProcess struct {
	Cmd         *exec.Cmd
	PID         int
	DebugURL    string
	UserDataDir string
}

// Kill stops the Chrome process.
func (p *ChromeProcess) Kill() error {
	if p.Cmd != nil && p.Cmd.Process != nil {
		return p.Cmd.Process.Kill()
	}
	return nil
}

// parseDebugURL reads Chrome stderr to find the WebSocket debugging URL.
func parseDebugURL(ctx context.Context, r interface{ Read([]byte) (int, error) }) (string, error) {
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 256)

	for {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("timeout waiting for Chrome debug URL. stderr so far: %s", string(buf))
		default:
		}

		n, err := r.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			lines := strings.Split(string(buf), "\n")
			for _, line := range lines {
				if strings.Contains(line, "DevTools listening on") {
					parts := strings.SplitN(line, "DevTools listening on ", 2)
					if len(parts) == 2 {
						return strings.TrimSpace(parts[1]), nil
					}
				}
			}
		}
		if err != nil {
			return "", fmt.Errorf("reading chrome stderr: %w (output: %s)", err, string(buf))
		}
	}
}

// IsRunning checks if a process with the given PID is still running.
func IsRunning(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// On Unix, FindProcess always succeeds. Send signal 0 to check.
	if runtime.GOOS != "windows" {
		err = proc.Signal(syscall.Signal(0))
		return err == nil
	}
	return true
}

// KillByPID kills a process by PID.
func KillByPID(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Kill()
}

// DebugPortFromURL extracts the port from a ws:// debug URL.
func DebugPortFromURL(wsURL string) int {
	// ws://127.0.0.1:9222/devtools/browser/...
	wsURL = strings.TrimPrefix(wsURL, "ws://")
	parts := strings.SplitN(wsURL, "/", 2)
	if len(parts) == 0 {
		return 0
	}
	hostPort := strings.SplitN(parts[0], ":", 2)
	if len(hostPort) < 2 {
		return 0
	}
	port, _ := strconv.Atoi(hostPort[1])
	return port
}
