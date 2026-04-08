package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

// CDPClient is a raw CDP WebSocket client that disconnects cleanly
// without closing the target — unlike chromedp.
type CDPClient struct {
	conn   net.Conn
	nextID atomic.Int64

	mu      sync.Mutex
	pending map[int64]chan *cdpResponse
	eventCh chan CDPEvent
	done    chan struct{}
}

type cdpResponse struct {
	Result json.RawMessage
	Error  string
}

// CDPEvent represents a CDP protocol event.
type CDPEvent struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// ConnectCDP connects to a CDP WebSocket endpoint.
func ConnectCDP(ctx context.Context, wsURL string) (*CDPClient, error) {
	conn, _, _, err := ws.Dial(ctx, wsURL)
	if err != nil {
		return nil, fmt.Errorf("connecting to %s: %w", wsURL, err)
	}

	c := &CDPClient{
		conn:    conn,
		pending: make(map[int64]chan *cdpResponse),
		eventCh: make(chan CDPEvent, 256),
		done:    make(chan struct{}),
	}

	go c.readLoop()
	return c, nil
}

// Send sends a CDP command and waits for the response.
func (c *CDPClient) Send(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.nextID.Add(1)

	msg := struct {
		ID     int64  `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params,omitempty"`
	}{ID: id, Method: method, Params: params}

	data, err := json.Marshal(msg)
	if err != nil {
		return nil, err
	}

	ch := make(chan *cdpResponse, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()

	if err := wsutil.WriteClientText(c.conn, data); err != nil {
		return nil, fmt.Errorf("sending CDP command: %w", err)
	}

	select {
	case resp := <-ch:
		if resp.Error != "" {
			return nil, fmt.Errorf("%s", resp.Error)
		}
		return resp.Result, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.done:
		return nil, fmt.Errorf("connection closed")
	}
}

// Events returns the channel for receiving CDP events.
func (c *CDPClient) Events() <-chan CDPEvent {
	return c.eventCh
}

// Close disconnects the WebSocket without closing the browser target.
func (c *CDPClient) Close() {
	select {
	case <-c.done:
		return
	default:
	}
	close(c.done)
	c.conn.Close()
}

func (c *CDPClient) readLoop() {
	for {
		select {
		case <-c.done:
			return
		default:
		}

		data, err := wsutil.ReadServerText(c.conn)
		if err != nil {
			return
		}

		var msg struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
			Params json.RawMessage `json:"params"`
		}

		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}

		if msg.ID > 0 {
			c.mu.Lock()
			ch, ok := c.pending[msg.ID]
			c.mu.Unlock()
			if ok {
				resp := &cdpResponse{Result: msg.Result}
				if msg.Error != nil {
					resp.Error = msg.Error.Message
				}
				ch <- resp
			}
		} else if msg.Method != "" {
			select {
			case c.eventCh <- CDPEvent{Method: msg.Method, Params: msg.Params}:
			default:
			}
		}
	}
}

// TargetWSURL returns the WebSocket URL for a specific page target.
func TargetWSURL(httpBase, targetID string) string {
	host := httpBase
	for _, prefix := range []string{"http://", "https://"} {
		if len(host) > len(prefix) && host[:len(prefix)] == prefix {
			host = host[len(prefix):]
		}
	}
	return fmt.Sprintf("ws://%s/devtools/page/%s", host, targetID)
}

// FetchTargets retrieves all targets from Chrome's HTTP endpoint.
func FetchTargets(httpBase string) ([]TargetInfo, error) {
	resp, err := http.Get(httpBase + "/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var targets []TargetInfo
	return targets, json.NewDecoder(resp.Body).Decode(&targets)
}

// TargetInfo represents a Chrome target.
type TargetInfo struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	URL   string `json:"url"`
	WSURL string `json:"webSocketDebuggerUrl"`
}

// WaitForTarget polls until the target has loaded (non-blank URL).
func WaitForTarget(httpBase, targetID string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		targets, err := FetchTargets(httpBase)
		if err == nil {
			for _, t := range targets {
				if t.ID == targetID && t.URL != "" && t.URL != "about:blank" {
					return nil
				}
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("target %s not ready after %s", targetID, timeout)
}
