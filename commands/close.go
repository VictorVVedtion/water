package commands

import (
	"fmt"
	"os"

	"github.com/anthropics/water/browser"
	"github.com/spf13/cobra"
)

func newCloseCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "close",
		Short: "Close the browser session",
		Long: `Kill the headless Chrome process and clean up the session.

Examples:
  water close`,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			sess, err := browser.LoadSession()
			if err != nil {
				return fmt.Errorf("no active session: %w", err)
			}

			// Kill Chrome
			if err := browser.KillByPID(sess.PID); err != nil {
				fmt.Fprintf(os.Stderr, "warning: could not kill process %d: %s\n", sess.PID, err)
			}

			// Clean up user data dir
			if sess.UserDataDir != "" {
				os.RemoveAll(sess.UserDataDir)
			}

			// Remove session file
			browser.DeleteSession()

			return w.JSON(map[string]any{
				"status": "closed",
				"pid":    sess.PID,
			})
		},
	}
}
