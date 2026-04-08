package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/water/browser"
	"github.com/anthropics/water/output"
	"github.com/spf13/cobra"
)

func newAxCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ax",
		Short: "Accessibility tree operations",
		Long: `Query the accessibility tree for semantic page understanding.
The accessibility tree is stable across page redesigns — Agent-friendly.

Examples:
  water ax tree                     Full accessibility tree
  water ax tree --depth 3           Limited depth
  water ax query --role link        Find all links
  water ax query --name "Sign in"   Find by accessible name`,
	}

	cmd.AddCommand(newAxTreeCmd(), newAxQueryCmd())
	return cmd
}

func newAxTreeCmd() *cobra.Command {
	var (
		depth   int
		timeout int
	)

	cmd := &cobra.Command{
		Use:   "tree",
		Short: "Get full accessibility tree",
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
			defer cancel()

			client, _, err := connectRaw(ctx)
			if err != nil {
				return err
			}
			defer client.Close()

			return getAXTree(ctx, client, w, depth, "", "")
		},
	}

	cmd.Flags().IntVar(&depth, "depth", 0, "Max depth (0 = unlimited)")
	cmd.Flags().IntVar(&timeout, "timeout", 10, "Timeout in seconds")
	return cmd
}

func newAxQueryCmd() *cobra.Command {
	var (
		role    string
		name    string
		timeout int
	)

	cmd := &cobra.Command{
		Use:   "query",
		Short: "Query accessibility tree by role/name",
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
			defer cancel()

			client, _, err := connectRaw(ctx)
			if err != nil {
				return err
			}
			defer client.Close()

			return getAXTree(ctx, client, w, 0, role, name)
		},
	}

	cmd.Flags().StringVar(&role, "role", "", "Filter by ARIA role (e.g., link, button, heading)")
	cmd.Flags().StringVar(&name, "name", "", "Filter by accessible name (supports * wildcard)")
	cmd.Flags().IntVar(&timeout, "timeout", 10, "Timeout in seconds")
	return cmd
}

func getAXTree(ctx context.Context, client *browser.CDPClient, w *output.Writer, maxDepth int, filterRole, filterName string) error {
	result, err := client.Send(ctx, "Accessibility.getFullAXTree", nil)
	if err != nil {
		return fmt.Errorf("getting accessibility tree: %w", err)
	}

	var treeResult struct {
		Nodes []axNode `json:"nodes"`
	}
	if err := json.Unmarshal(result, &treeResult); err != nil {
		return fmt.Errorf("parsing AX tree: %w", err)
	}

	for _, node := range treeResult.Nodes {
		if node.Ignored {
			continue
		}

		role := axVal(node.Role)
		name := axVal(node.Name)

		// Skip noise
		if role == "none" || role == "generic" || role == "InlineTextBox" {
			continue
		}

		// Apply filters
		if filterRole != "" && !strings.EqualFold(role, filterRole) {
			continue
		}
		if filterName != "" && !matchName(name, filterName) {
			continue
		}

		item := map[string]any{
			"id":   node.NodeID,
			"role": role,
		}
		if name != "" {
			item["name"] = name
		}
		if v := axVal(node.Value); v != "" {
			item["value"] = v
		}
		if v := axVal(node.Description); v != "" {
			item["description"] = v
		}
		if node.BackendDOMNodeID > 0 {
			item["backendNodeId"] = node.BackendDOMNodeID
		}
		if len(node.ChildIDs) > 0 {
			item["children"] = node.ChildIDs
		}

		// Properties
		for _, prop := range node.Properties {
			if prop.Value.Value != nil {
				item[prop.Name] = prop.Value.Value
			}
		}

		w.JSON(item)
	}
	return nil
}

type axNode struct {
	NodeID           string     `json:"nodeId"`
	Ignored          bool       `json:"ignored"`
	Role             axValue    `json:"role"`
	Name             axValue    `json:"name"`
	Value            axValue    `json:"value"`
	Description      axValue    `json:"description"`
	BackendDOMNodeID int        `json:"backendDOMNodeId"`
	ChildIDs         []string   `json:"childIds"`
	Properties       []axProp   `json:"properties"`
}

type axValue struct {
	Type  string `json:"type"`
	Value any    `json:"value"`
}

type axProp struct {
	Name  string  `json:"name"`
	Value axValue `json:"value"`
}

func axVal(v axValue) string {
	if v.Value == nil {
		return ""
	}
	return fmt.Sprintf("%v", v.Value)
}

func matchName(value, pattern string) bool {
	if pattern == "" {
		return true
	}
	p := strings.ToLower(pattern)
	v := strings.ToLower(value)

	if strings.HasPrefix(p, "*") && strings.HasSuffix(p, "*") {
		return strings.Contains(v, strings.Trim(p, "*"))
	}
	if strings.HasPrefix(p, "*") {
		return strings.HasSuffix(v, strings.TrimPrefix(p, "*"))
	}
	if strings.HasSuffix(p, "*") {
		return strings.HasPrefix(v, strings.TrimSuffix(p, "*"))
	}
	return v == p
}
