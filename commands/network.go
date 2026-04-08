package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func newNetworkCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "network",
		Short: "Network operations",
		Long: `Monitor and control network traffic.

Examples:
  water network listen              Stream all network events (NDJSON)
  water network listen --filter "api"`,
	}

	cmd.AddCommand(newNetworkListenCmd())
	return cmd
}

func newNetworkListenCmd() *cobra.Command {
	var (
		filter  string
		timeout int
	)

	cmd := &cobra.Command{
		Use:   "listen",
		Short: "Stream network events as NDJSON",
		Long: `Listen to all network requests and responses in real-time.
Output is NDJSON — one JSON object per line, perfect for piping.

Examples:
  water network listen
  water network listen | jq 'select(.status >= 400)'
  water network listen --filter "api"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			var ctx context.Context
			var cancel context.CancelFunc
			if timeout > 0 {
				ctx, cancel = context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
			} else {
				ctx, cancel = context.WithCancel(context.Background())
			}
			defer cancel()

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, os.Interrupt)
			go func() {
				<-sigCh
				cancel()
			}()

			client, _, err := connectRaw(ctx)
			if err != nil {
				return err
			}
			defer client.Close()

			// Enable network domain
			if _, err := client.Send(ctx, "Network.enable", nil); err != nil {
				return fmt.Errorf("enabling network: %w", err)
			}

			fmt.Fprintln(os.Stderr, "listening for network events... (Ctrl+C to stop)")

			for {
				select {
				case event, ok := <-client.Events():
					if !ok {
						return nil
					}

					switch event.Method {
					case "Network.requestWillBeSent":
						var params struct {
							RequestID string `json:"requestId"`
							Request   struct {
								URL    string `json:"url"`
								Method string `json:"method"`
							} `json:"request"`
							Type string `json:"type"`
						}
						json.Unmarshal(event.Params, &params)
						if filter != "" && !strings.Contains(strings.ToLower(params.Request.URL), strings.ToLower(filter)) {
							continue
						}
						w.JSON(map[string]any{
							"event":  "request",
							"id":     params.RequestID,
							"method": params.Request.Method,
							"url":    params.Request.URL,
							"type":   params.Type,
						})

					case "Network.responseReceived":
						var params struct {
							RequestID string `json:"requestId"`
							Response  struct {
								URL      string  `json:"url"`
								Status   int     `json:"status"`
								MimeType string  `json:"mimeType"`
								Size     float64 `json:"encodedDataLength"`
							} `json:"response"`
						}
						json.Unmarshal(event.Params, &params)
						if filter != "" && !strings.Contains(strings.ToLower(params.Response.URL), strings.ToLower(filter)) {
							continue
						}
						w.JSON(map[string]any{
							"event":    "response",
							"id":       params.RequestID,
							"url":      params.Response.URL,
							"status":   params.Response.Status,
							"mimeType": params.Response.MimeType,
						})

					case "Network.loadingFailed":
						var params struct {
							RequestID string `json:"requestId"`
							ErrorText string `json:"errorText"`
						}
						json.Unmarshal(event.Params, &params)
						w.JSON(map[string]any{
							"event": "failed",
							"id":    params.RequestID,
							"error": params.ErrorText,
						})

					case "Network.webSocketFrameReceived":
						var params struct {
							RequestID string `json:"requestId"`
							Response  struct {
								PayloadData string `json:"payloadData"`
							} `json:"response"`
						}
						json.Unmarshal(event.Params, &params)
						w.JSON(map[string]any{
							"event":   "ws_received",
							"id":      params.RequestID,
							"payload": truncate(params.Response.PayloadData, 1000),
						})
					}

				case <-ctx.Done():
					return nil
				}
			}
		},
	}

	cmd.Flags().StringVar(&filter, "filter", "", "URL pattern filter")
	cmd.Flags().IntVar(&timeout, "timeout", 0, "Timeout in seconds (0 = unlimited)")
	return cmd
}
