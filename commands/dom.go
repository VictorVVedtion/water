package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/anthropics/water/browser"
	"github.com/anthropics/water/output"
	"github.com/spf13/cobra"
)

func newDomCmd() *cobra.Command {
	var (
		semantic bool
		depth    int
		selector string
		timeout  int
	)

	cmd := &cobra.Command{
		Use:   "dom",
		Short: "Get DOM structure",
		Long: `Extract DOM structure as structured JSON output.

Examples:
  water dom                         Full DOM tree (NDJSON)
  water dom --semantic              Semantic elements only
  water dom --selector "h1"         Query specific elements
  water dom --depth 3               Limit tree depth`,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
			defer cancel()

			client, _, err := connectRaw(ctx)
			if err != nil {
				return err
			}
			defer client.Close()

			if selector != "" {
				return queryDOMRaw(ctx, client, w, selector)
			}
			if semantic {
				return semanticDOMRaw(ctx, client, w)
			}
			return fullDOMRaw(ctx, client, w, depth)
		},
	}

	cmd.Flags().BoolVar(&semantic, "semantic", false, "Show only semantic elements")
	cmd.Flags().IntVar(&depth, "depth", -1, "Max depth (-1 = unlimited)")
	cmd.Flags().StringVar(&selector, "selector", "", "CSS selector to query")
	cmd.Flags().IntVar(&timeout, "timeout", 10, "Timeout in seconds")
	return cmd
}

func queryDOMRaw(ctx context.Context, client *browser.CDPClient, w *output.Writer, sel string) error {
	// Get document root
	docResult, err := client.Send(ctx, "DOM.getDocument", nil)
	if err != nil {
		return fmt.Errorf("getting document: %w", err)
	}
	var doc struct {
		Root struct {
			NodeID int `json:"nodeId"`
		} `json:"root"`
	}
	json.Unmarshal(docResult, &doc)

	// Query all matching nodes
	result, err := client.Send(ctx, "DOM.querySelectorAll", map[string]any{
		"nodeId":   doc.Root.NodeID,
		"selector": sel,
	})
	if err != nil {
		return fmt.Errorf("querying: %w", err)
	}

	var queryResult struct {
		NodeIDs []int `json:"nodeIds"`
	}
	json.Unmarshal(result, &queryResult)

	for _, nodeID := range queryResult.NodeIDs {
		// Get outer HTML for each node
		htmlResult, err := client.Send(ctx, "DOM.getOuterHTML", map[string]any{
			"nodeId": nodeID,
		})
		if err != nil {
			continue
		}
		var html struct {
			OuterHTML string `json:"outerHTML"`
		}
		json.Unmarshal(htmlResult, &html)

		w.JSON(map[string]any{
			"nodeId": nodeID,
			"html":   truncate(html.OuterHTML, 500),
		})
	}
	return nil
}

func semanticDOMRaw(ctx context.Context, client *browser.CDPClient, w *output.Writer) error {
	expr := `(() => {
		const els = document.querySelectorAll('a, button, input, select, textarea, h1, h2, h3, h4, h5, h6, img, nav, main, header, footer, section, article, form, label, [role]');
		return Array.from(els).map(el => ({
			tag: el.tagName.toLowerCase(),
			role: el.getAttribute('role') || '',
			name: el.getAttribute('aria-label') || el.textContent?.trim().substring(0, 200) || '',
			href: el.getAttribute('href') || '',
			type: el.getAttribute('type') || '',
			id: el.id || '',
			class: el.className || '',
			value: el.value || ''
		})).filter(e => e.name || e.href || e.role);
	})()`

	result, err := client.Send(ctx, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
	})
	if err != nil {
		return fmt.Errorf("getting semantic DOM: %w", err)
	}

	var evalResult struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
	}
	json.Unmarshal(result, &evalResult)

	var elements []map[string]any
	json.Unmarshal(evalResult.Result.Value, &elements)

	for _, el := range elements {
		// Clean empty fields
		clean := make(map[string]any)
		for k, v := range el {
			if s, ok := v.(string); ok && s == "" {
				continue
			}
			clean[k] = v
		}
		w.JSON(clean)
	}
	return nil
}

func fullDOMRaw(ctx context.Context, client *browser.CDPClient, w *output.Writer, maxDepth int) error {
	d := -1
	if maxDepth >= 0 {
		d = maxDepth
	}

	result, err := client.Send(ctx, "DOM.getDocument", map[string]any{
		"depth": d,
	})
	if err != nil {
		return fmt.Errorf("getting document: %w", err)
	}

	var doc struct {
		Root json.RawMessage `json:"root"`
	}
	json.Unmarshal(result, &doc)

	// Flatten the node tree into NDJSON
	var root cdpNode
	json.Unmarshal(doc.Root, &root)
	flattenCDPNode(w, &root, 0, maxDepth)
	return nil
}

type cdpNode struct {
	NodeID     int        `json:"nodeId"`
	NodeType   int        `json:"nodeType"`
	NodeName   string     `json:"nodeName"`
	LocalName  string     `json:"localName"`
	NodeValue  string     `json:"nodeValue"`
	Attributes []string   `json:"attributes"`
	Children   []*cdpNode `json:"children"`
}

func flattenCDPNode(w *output.Writer, node *cdpNode, depth, maxDepth int) {
	if maxDepth >= 0 && depth > maxDepth {
		return
	}

	if node.NodeType == 1 { // ELEMENT_NODE
		item := map[string]any{
			"tag":   node.LocalName,
			"depth": depth,
		}
		for i := 0; i+1 < len(node.Attributes); i += 2 {
			item[node.Attributes[i]] = node.Attributes[i+1]
		}
		w.JSON(item)
	} else if node.NodeType == 3 { // TEXT_NODE
		text := node.NodeValue
		if len(text) > 0 && text != " " && text != "\n" {
			w.JSON(map[string]any{
				"type":  "text",
				"depth": depth,
				"value": truncate(text, 200),
			})
		}
	}

	for _, child := range node.Children {
		flattenCDPNode(w, child, depth+1, maxDepth)
	}
}
