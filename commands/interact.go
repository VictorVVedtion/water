package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

func newClickCmd() *cobra.Command {
	var (
		role     string
		name     string
		selector string
		text     string
		timeout  int
	)

	cmd := &cobra.Command{
		Use:   "click",
		Short: "Click an element",
		Long: `Click an element by semantic role, name, text content, or CSS selector.

Examples:
  water click --role button --name "Sign in"
  water click --text "Submit"
  water click --selector "#login-btn"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
			defer cancel()

			client, _, err := connectRaw(ctx)
			if err != nil {
				return err
			}
			defer client.Close()

			var jsExpr string
			switch {
			case selector != "":
				jsExpr = fmt.Sprintf(`(() => { const el = document.querySelector(%q); if(el){el.click();return el.tagName} return null })()`, selector)
			case text != "":
				jsExpr = fmt.Sprintf(`(() => {
					const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_ELEMENT);
					while(walker.nextNode()){
						const el = walker.currentNode;
						if(el.textContent.trim() === %q && el.offsetParent !== null){
							el.click(); return el.tagName.toLowerCase();
						}
					}
					return null;
				})()`, text)
			case role != "" || name != "":
				jsExpr = fmt.Sprintf(`(() => {
					const els = document.querySelectorAll('[role=%q], %s');
					for(const el of els){
						const ariaName = el.getAttribute('aria-label') || el.textContent?.trim() || '';
						if(%q === '' || ariaName.toLowerCase().includes(%q.toLowerCase())){
							el.click(); return el.tagName.toLowerCase();
						}
					}
					return null;
				})()`, role, roleToTag(role), name, name)
			default:
				return fmt.Errorf("specify --role, --name, --text, or --selector")
			}

			result, err := client.Send(ctx, "Runtime.evaluate", map[string]any{
				"expression":    jsExpr,
				"returnByValue": true,
			})
			if err != nil {
				return fmt.Errorf("clicking: %w", err)
			}

			var evalResult struct {
				Result struct {
					Value json.RawMessage `json:"value"`
				} `json:"result"`
			}
			json.Unmarshal(result, &evalResult)

			return w.JSON(map[string]any{
				"action": "click",
				"role":   role,
				"name":   name,
				"text":   text,
				"status": "ok",
				"target": json.RawMessage(evalResult.Result.Value),
			})
		},
	}

	cmd.Flags().StringVar(&role, "role", "", "ARIA role (button, link, etc.)")
	cmd.Flags().StringVar(&name, "name", "", "Accessible name")
	cmd.Flags().StringVar(&selector, "selector", "", "CSS selector")
	cmd.Flags().StringVar(&text, "text", "", "Visible text content")
	cmd.Flags().IntVar(&timeout, "timeout", 10, "Timeout in seconds")
	return cmd
}

func newTypeCmd() *cobra.Command {
	var (
		role     string
		name     string
		selector string
		value    string
		clear    bool
		timeout  int
	)

	cmd := &cobra.Command{
		Use:   "type",
		Short: "Type text into an input",
		Long: `Type text into an input field by semantic role, name, or CSS selector.

Examples:
  water type --name "Email" --value "user@example.com"
  water type --role textbox --value "hello"
  water type --selector "#search" --value "query" --clear`,
		RunE: func(cmd *cobra.Command, args []string) error {
			w := writer()

			if value == "" {
				return fmt.Errorf("--value is required")
			}

			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
			defer cancel()

			client, _, err := connectRaw(ctx)
			if err != nil {
				return err
			}
			defer client.Close()

			clearJS := ""
			if clear {
				clearJS = "el.value = '';"
			}

			var jsExpr string
			switch {
			case selector != "":
				jsExpr = fmt.Sprintf(`(() => {
					const el = document.querySelector(%q);
					if(!el) return null;
					%s
					el.focus();
					el.value = %q;
					el.dispatchEvent(new Event('input', {bubbles:true}));
					el.dispatchEvent(new Event('change', {bubbles:true}));
					return el.tagName.toLowerCase();
				})()`, selector, clearJS, value)
			case role != "" || name != "":
				jsExpr = fmt.Sprintf(`(() => {
					const els = document.querySelectorAll('input, textarea, select, [contenteditable], [role=textbox], [role=searchbox]');
					for(const el of els){
						const ariaName = el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.getAttribute('name') || '';
						if(%q === '' || ariaName.toLowerCase().includes(%q.toLowerCase())){
							%s
							el.focus();
							el.value = %q;
							el.dispatchEvent(new Event('input', {bubbles:true}));
							el.dispatchEvent(new Event('change', {bubbles:true}));
							return el.tagName.toLowerCase();
						}
					}
					return null;
				})()`, name, name, clearJS, value)
			default:
				return fmt.Errorf("specify --role, --name, or --selector")
			}

			_, err = client.Send(ctx, "Runtime.evaluate", map[string]any{
				"expression":    jsExpr,
				"returnByValue": true,
			})
			if err != nil {
				return fmt.Errorf("typing: %w", err)
			}

			return w.JSON(map[string]any{
				"action": "type",
				"value":  value,
				"status": "ok",
			})
		},
	}

	cmd.Flags().StringVar(&role, "role", "", "ARIA role")
	cmd.Flags().StringVar(&name, "name", "", "Accessible name or placeholder")
	cmd.Flags().StringVar(&selector, "selector", "", "CSS selector")
	cmd.Flags().StringVar(&value, "value", "", "Text to type")
	cmd.Flags().BoolVar(&clear, "clear", false, "Clear field before typing")
	cmd.Flags().IntVar(&timeout, "timeout", 10, "Timeout in seconds")
	return cmd
}

func roleToTag(role string) string {
	switch role {
	case "button":
		return "button"
	case "link":
		return "a"
	case "textbox", "searchbox":
		return "input"
	case "heading":
		return "h1, h2, h3, h4, h5, h6"
	default:
		return role
	}
}
