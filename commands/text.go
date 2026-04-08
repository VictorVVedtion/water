package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

func newTextCmd() *cobra.Command {
	var (
		selector string
		timeout  int
	)

	cmd := &cobra.Command{
		Use:   "text",
		Short: "Extract text content",
		Long: `Extract the visible text content of the page or a specific element.

Examples:
  water text                        Full page text
  water text --selector "article"   Text from specific element
  water text --selector "h1"        Just the heading`,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			sel := "body"
			if selector != "" {
				sel = selector
			}

			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
			defer cancel()

			client, _, err := connectRaw(ctx)
			if err != nil {
				return err
			}
			defer client.Close()

			expr := fmt.Sprintf(`document.querySelector(%q)?.innerText || ""`, sel)
			result, err := client.Send(ctx, "Runtime.evaluate", map[string]any{
				"expression":    expr,
				"returnByValue": true,
			})
			if err != nil {
				return fmt.Errorf("extracting text: %w", err)
			}

			var evalResult struct {
				Result struct {
					Value json.RawMessage `json:"value"`
				} `json:"result"`
			}
			json.Unmarshal(result, &evalResult)

			var text string
			json.Unmarshal(evalResult.Result.Value, &text)

			if formatFlag == "raw" {
				fmt.Print(text)
				return nil
			}

			return w.JSON(map[string]any{
				"selector": sel,
				"text":     text,
				"length":   len(text),
			})
		},
	}

	cmd.Flags().StringVar(&selector, "selector", "", "CSS selector (default: body)")
	cmd.Flags().IntVar(&timeout, "timeout", 10, "Timeout in seconds")
	return cmd
}
