package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
)

func newEvalCmd() *cobra.Command {
	var (
		file    string
		timeout int
	)

	cmd := &cobra.Command{
		Use:   "eval [expression]",
		Short: "Execute JavaScript",
		Long: `Execute a JavaScript expression in the page context and return the result as JSON.

Examples:
  water eval "document.title"
  water eval "document.querySelectorAll('a').length"
  water eval "JSON.stringify(performance.timing)"
  water eval --file script.js`,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			var expr string
			if file != "" {
				data, err := os.ReadFile(file)
				if err != nil {
					return fmt.Errorf("reading script file: %w", err)
				}
				expr = string(data)
			} else if len(args) > 0 {
				expr = args[0]
			} else {
				return fmt.Errorf("provide an expression or --file")
			}

			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
			defer cancel()

			client, _, err := connectRaw(ctx)
			if err != nil {
				return err
			}
			defer client.Close()

			result, err := client.Send(ctx, "Runtime.evaluate", map[string]any{
				"expression":    expr,
				"returnByValue": true,
			})
			if err != nil {
				return fmt.Errorf("evaluating: %w", err)
			}

			// Parse the result
			var evalResult struct {
				Result struct {
					Type  string          `json:"type"`
					Value json.RawMessage `json:"value"`
				} `json:"result"`
				ExceptionDetails *struct {
					Text string `json:"text"`
				} `json:"exceptionDetails"`
			}
			if err := json.Unmarshal(result, &evalResult); err != nil {
				return w.JSON(map[string]any{"result": string(result)})
			}

			if evalResult.ExceptionDetails != nil {
				return fmt.Errorf("JS error: %s", evalResult.ExceptionDetails.Text)
			}

			return w.JSON(map[string]any{"result": json.RawMessage(evalResult.Result.Value)})
		},
	}

	cmd.Flags().StringVar(&file, "file", "", "JavaScript file to execute")
	cmd.Flags().IntVar(&timeout, "timeout", 10, "Timeout in seconds")
	return cmd
}
