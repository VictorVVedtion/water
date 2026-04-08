package commands

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
)

func newScreenshotCmd() *cobra.Command {
	var (
		outFile  string
		full     bool
		selector string
		quality  int
		imgFmt   string
		timeout  int
	)

	cmd := &cobra.Command{
		Use:   "screenshot",
		Short: "Take a screenshot",
		Long: `Capture a screenshot of the current page.

Examples:
  water screenshot                      Screenshot to stdout (base64)
  water screenshot -o page.png          Save to file
  water screenshot --full               Full page screenshot
  water screenshot --format webp -q 80  WebP with quality`,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
			defer cancel()

			client, _, err := connectRaw(ctx)
			if err != nil {
				return err
			}
			defer client.Close()

			params := map[string]any{
				"format": imgFmt,
			}
			if quality > 0 && imgFmt != "png" {
				params["quality"] = quality
			}
			if full {
				// Get page dimensions for full page screenshot
				metrics, mErr := client.Send(ctx, "Page.getLayoutMetrics", nil)
				if mErr == nil {
					var layout struct {
						ContentSize struct {
							Width  float64 `json:"width"`
							Height float64 `json:"height"`
						} `json:"contentSize"`
					}
					json.Unmarshal(metrics, &layout)
					params["clip"] = map[string]any{
						"x":      0,
						"y":      0,
						"width":  layout.ContentSize.Width,
						"height": layout.ContentSize.Height,
						"scale":  1,
					}
					params["captureBeyondViewport"] = true
				}
			}

			result, err := client.Send(ctx, "Page.captureScreenshot", params)
			if err != nil {
				return fmt.Errorf("screenshot: %w", err)
			}

			var screenshotResult struct {
				Data string `json:"data"`
			}
			json.Unmarshal(result, &screenshotResult)

			buf, _ := base64.StdEncoding.DecodeString(screenshotResult.Data)

			if outFile != "" {
				if err := os.WriteFile(outFile, buf, 0o644); err != nil {
					return fmt.Errorf("writing screenshot: %w", err)
				}
				return w.JSON(map[string]any{
					"status": "saved",
					"path":   outFile,
					"size":   len(buf),
					"format": imgFmt,
				})
			}

			return w.JSON(map[string]any{
				"format": imgFmt,
				"size":   len(buf),
				"data":   screenshotResult.Data,
			})
		},
	}

	cmd.Flags().StringVarP(&outFile, "output", "o", "", "Output file path")
	cmd.Flags().BoolVar(&full, "full", false, "Full page screenshot")
	cmd.Flags().StringVar(&selector, "selector", "", "Element CSS selector")
	cmd.Flags().IntVarP(&quality, "quality", "q", 90, "Image quality (jpeg/webp)")
	cmd.Flags().StringVar(&imgFmt, "format", "png", "Image format: png, jpeg, webp")
	cmd.Flags().IntVar(&timeout, "timeout", 10, "Timeout in seconds")
	return cmd
}
