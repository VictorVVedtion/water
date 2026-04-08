package commands

import (
	"context"
	"fmt"
	"net/http"
	"os"

	"github.com/anthropics/water/browser"
	"github.com/anthropics/water/output"
	"github.com/spf13/cobra"
)

var (
	formatFlag string
	Version    = "dev"
)

// NewRootCmd creates the root water command.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "water",
		Short: "Be Water. Turn any webpage into a CLI.",
		Long: `Water CLI — Be Water, my friend.

Turn any webpage into structured CLI commands with JSON output.
Agent-friendly browser automation powered by Chrome DevTools Protocol.

  water open https://example.com    Open a page
  water dom --semantic              Get semantic DOM structure (NDJSON)
  water ax tree                     Get accessibility tree
  water click --role button         Click by semantic role
  water eval "document.title"       Execute JavaScript
  water screenshot -o page.png      Take a screenshot
  water network listen              Stream network events`,
		SilenceUsage: true,
	}

	root.PersistentFlags().StringVarP(&formatFlag, "format", "f", "json", "Output format: json, table, csv, raw")

	root.AddCommand(
		newOpenCmd(),
		newCloseCmd(),
		newDomCmd(),
		newAxCmd(),
		newClickCmd(),
		newTypeCmd(),
		newScreenshotCmd(),
		newEvalCmd(),
		newTextCmd(),
		newNetworkCmd(),
		newTargetsCmd(),
		newVersionCmd(),
	)

	return root
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("water %s\n", Version)
		},
	}
}

// writer returns the output writer based on --format flag.
func writer() *output.Writer {
	return output.NewWriter(formatFlag)
}

// connectRaw loads the session and returns a raw CDP client that won't close the target.
func connectRaw(ctx context.Context) (*browser.CDPClient, *browser.Session, error) {
	sess, err := browser.LoadSession()
	if err != nil {
		return nil, nil, err
	}

	wsURL := browser.TargetWSURL(sess.HTTPURL, sess.TargetID)
	client, err := browser.ConnectCDP(ctx, wsURL)
	if err != nil {
		return nil, nil, fmt.Errorf("connecting to target: %w", err)
	}

	return client, sess, nil
}

// getTargetID fetches the first page target from Chrome's /json endpoint.
func getTargetID(httpBase string) (string, error) {
	targets, err := browser.FetchTargets(httpBase)
	if err != nil {
		return "", err
	}
	for _, t := range targets {
		if t.Type == "page" {
			return t.ID, nil
		}
	}
	return "", fmt.Errorf("no page target found")
}

// httpURLFromDebug derives the HTTP endpoint from a WebSocket debug URL.
func httpURLFromDebug(wsURL string) string {
	u := ""
	for i, c := range wsURL {
		if i >= 5 && c == '/' && wsURL[i-1] != '/' {
			u = "http://" + wsURL[5:i]
			break
		}
	}
	if u == "" {
		// Fallback: manual parse ws://host:port/...
		s := wsURL
		for _, prefix := range []string{"ws://", "wss://"} {
			if len(s) > len(prefix) && s[:len(prefix)] == prefix {
				s = s[len(prefix):]
			}
		}
		for i, c := range s {
			if c == '/' {
				s = s[:i]
				break
			}
		}
		u = "http://" + s
	}
	return u
}

func exitErr(err error) {
	fmt.Fprintf(os.Stderr, "error: %s\n", err)
	os.Exit(1)
}

// Helper for targets command
func fetchTargetsHTTP(httpBase string) ([]map[string]any, error) {
	resp, err := http.Get(httpBase + "/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var targets []map[string]any
	return targets, decodeJSON(resp.Body, &targets)
}
