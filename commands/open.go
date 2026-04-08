package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/anthropics/water/browser"
	"github.com/spf13/cobra"
)

func newOpenCmd() *cobra.Command {
	var (
		port    int
		timeout int
	)

	cmd := &cobra.Command{
		Use:   "open <url>",
		Short: "Open a page in headless Chrome",
		Long: `Launch headless Chrome (or reuse existing session) and navigate to a URL.
The session persists for subsequent commands.

Examples:
  water open https://example.com
  water open https://github.com/trending --port 9222`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pageURL := args[0]
			w := writer()

			// Reuse existing session if available
			if browser.HasSession() {
				sess, err := browser.LoadSession()
				if err == nil {
					// Navigate via raw CDP
					ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
					defer cancel()

					client, _, connectErr := connectRaw(ctx)
					if connectErr == nil {
						_, navErr := client.Send(ctx, "Page.navigate", map[string]any{"url": pageURL})
						client.Close()
						if navErr == nil {
							sess.PageURL = pageURL
							browser.SaveSession(sess)
							return w.JSON(map[string]any{
								"status": "navigated", "url": pageURL,
								"pid": sess.PID, "reused": true,
							})
						}
					}
					browser.DeleteSession()
				}
			}

			// Launch new Chrome
			chrome, err := browser.Launch(port)
			if err != nil {
				return fmt.Errorf("launching chrome: %w", err)
			}

			httpBase := httpURLFromDebug(chrome.DebugURL)

			// Create a new tab via Chrome HTTP API (persists independently)
			targetID, err := createTargetViaHTTP(httpBase, pageURL)
			if err != nil {
				chrome.Kill()
				return fmt.Errorf("creating page: %w", err)
			}

			// Wait for page to start loading
			browser.WaitForTarget(httpBase, targetID, time.Duration(timeout)*time.Second)

			sess := &browser.Session{
				PID:         chrome.PID,
				DebugURL:    chrome.DebugURL,
				HTTPURL:     httpBase,
				TargetID:    targetID,
				PageURL:     pageURL,
				UserDataDir: chrome.UserDataDir,
				CreatedAt:   time.Now(),
			}
			if err := browser.SaveSession(sess); err != nil {
				return fmt.Errorf("saving session: %w", err)
			}

			return w.JSON(map[string]any{
				"status":    "opened",
				"url":       pageURL,
				"pid":       chrome.PID,
				"debug_url": chrome.DebugURL,
				"target_id": targetID,
			})
		},
	}

	cmd.Flags().IntVar(&port, "port", 0, "Chrome debugging port (0 = auto)")
	cmd.Flags().IntVar(&timeout, "timeout", 30, "Navigation timeout in seconds")
	return cmd
}

func createTargetViaHTTP(httpBase, pageURL string) (string, error) {
	endpoint := fmt.Sprintf("%s/json/new?%s", httpBase, url.QueryEscape(pageURL))
	req, err := http.NewRequest(http.MethodPut, endpoint, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("creating target: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("parsing response: %w (body: %s)", err, string(body))
	}
	if result.ID == "" {
		return "", fmt.Errorf("empty target ID")
	}
	return result.ID, nil
}
