package commands

import (
	"fmt"

	"github.com/anthropics/water/browser"
	"github.com/spf13/cobra"
)

func newTargetsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "targets",
		Short: "List browser targets (tabs, workers, etc.)",
		Long: `List all available browser targets in the current session.

Examples:
  water targets
  water targets -f table`,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			sess, err := browser.LoadSession()
			if err != nil {
				return err
			}

			targets, err := browser.FetchTargets(sess.HTTPURL)
			if err != nil {
				return fmt.Errorf("fetching targets: %w", err)
			}

			if formatFlag == "table" {
				headers := []string{"id", "type", "title", "url"}
				rows := make([][]string, 0, len(targets))
				for _, t := range targets {
					rows = append(rows, []string{
						truncate(t.ID, 12),
						t.Type,
						truncate(t.Title, 40),
						truncate(t.URL, 60),
					})
				}
				return w.Table(headers, rows)
			}

			for _, t := range targets {
				w.JSON(map[string]any{
					"id":    t.ID,
					"type":  t.Type,
					"title": t.Title,
					"url":   t.URL,
				})
			}
			return nil
		},
	}
}
