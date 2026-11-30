// Package obs is a minimal synchronous client for the OBS WebSocket v5 protocol.
package obs

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/gorilla/websocket"
)

const (
	DefaultURL     = "ws://127.0.0.1:4455"
	ConnectTimeout = 3 * time.Second
	RequestTimeout = 5 * time.Second
)

// OBS WebSocket opcodes.
const (
	opHello           = 0
	opIdentify        = 1
	opIdentified      = 2
	opRequest         = 6
	opRequestResponse = 7
)

// Request status codes worth special-casing.
const (
	CodeOutputRunning    = 500
	CodeOutputNotRunning = 501
)

type message struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
}

// RequestError is returned when OBS answers a request with a failure status.
type RequestError struct {
	RequestType string
	Code        int
	Comment     string
}

func (e *RequestError) Error() string {
	if e.Comment != "" {
		return fmt.Sprintf("%s request failed (code %d): %s", e.RequestType, e.Code, e.Comment)
	}
	return fmt.Sprintf("%s request failed (code %d)", e.RequestType, e.Code)
}

// Client is a connected, identified OBS WebSocket session. It is not safe
// for concurrent use.
type Client struct {
	conn           *websocket.Conn
	RequestTimeout time.Duration
}

// Connect dials OBS and completes the Hello/Identify handshake. password may
// be empty if OBS authentication is disabled.
func Connect(url, password string) (*Client, error) {
	dialer := websocket.Dialer{HandshakeTimeout: ConnectTimeout}
	conn, _, err := dialer.Dial(url, nil)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", url, err)
	}
	c := &Client{conn: conn, RequestTimeout: RequestTimeout}
	if err := c.identify(password); err != nil {
		conn.Close()
		return nil, err
	}
	return c, nil
}

func (c *Client) identify(password string) error {
	deadline := time.Now().Add(ConnectTimeout)
	_ = c.conn.SetReadDeadline(deadline)

	var hello struct {
		RPCVersion     int `json:"rpcVersion"`
		Authentication *struct {
			Challenge string `json:"challenge"`
			Salt      string `json:"salt"`
		} `json:"authentication"`
	}
	if err := c.readOp(opHello, &hello); err != nil {
		return fmt.Errorf("waiting for Hello: %w", err)
	}

	identify := map[string]any{
		"rpcVersion":         max(hello.RPCVersion, 1),
		"eventSubscriptions": 0, // we only issue requests
	}
	if a := hello.Authentication; a != nil {
		if password == "" {
			return errors.New("OBS requires a WebSocket password (set SMART_GRECORDING_OBS_PASSWORD)")
		}
		identify["authentication"] = authString(password, a.Salt, a.Challenge)
	}
	if err := c.conn.WriteJSON(map[string]any{"op": opIdentify, "d": identify}); err != nil {
		return fmt.Errorf("sending Identify: %w", err)
	}
	if err := c.readOp(opIdentified, nil); err != nil {
		return fmt.Errorf("waiting for Identified: %w", err)
	}
	return nil
}

func authString(password, salt, challenge string) string {
	h := sha256.Sum256([]byte(password + salt))
	secret := base64.StdEncoding.EncodeToString(h[:])
	h = sha256.Sum256([]byte(secret + challenge))
	return base64.StdEncoding.EncodeToString(h[:])
}

// readOp reads messages until one with the given opcode arrives, decoding its
// payload into out (if non-nil). The caller sets the read deadline.
func (c *Client) readOp(op int, out any) error {
	for {
		var m message
		if err := c.conn.ReadJSON(&m); err != nil {
			return err
		}
		if m.Op != op {
			continue
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(m.D, out)
	}
}

// Request sends a request and waits for its response, decoding responseData
// into out (if non-nil).
func (c *Client) Request(requestType string, data any, out any) error {
	id := newID()
	d := map[string]any{"requestType": requestType, "requestId": id}
	if data != nil {
		d["requestData"] = data
	}
	if err := c.conn.WriteJSON(map[string]any{"op": opRequest, "d": d}); err != nil {
		return fmt.Errorf("sending %s: %w", requestType, err)
	}

	_ = c.conn.SetReadDeadline(time.Now().Add(c.RequestTimeout))
	for {
		var resp struct {
			RequestID     string `json:"requestId"`
			RequestStatus struct {
				Result  bool   `json:"result"`
				Code    int    `json:"code"`
				Comment string `json:"comment"`
			} `json:"requestStatus"`
			ResponseData json.RawMessage `json:"responseData"`
		}
		if err := c.readOp(opRequestResponse, &resp); err != nil {
			return fmt.Errorf("waiting for %s response: %w", requestType, err)
		}
		if resp.RequestID != id {
			continue
		}
		if !resp.RequestStatus.Result {
			return &RequestError{requestType, resp.RequestStatus.Code, resp.RequestStatus.Comment}
		}
		if out != nil && len(resp.ResponseData) > 0 {
			return json.Unmarshal(resp.ResponseData, out)
		}
		return nil
	}
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// SceneExists reports whether a scene with exactly this name exists.
func (c *Client) SceneExists(name string) (bool, error) {
	var resp struct {
		Scenes []struct {
			SceneName string `json:"sceneName"`
		} `json:"scenes"`
	}
	if err := c.Request("GetSceneList", nil, &resp); err != nil {
		return false, err
	}
	for _, s := range resp.Scenes {
		if s.SceneName == name {
			return true, nil
		}
	}
	return false, nil
}

func (c *Client) CreateScene(name string) error {
	return c.Request("CreateScene", map[string]string{"sceneName": name}, nil)
}

func (c *Client) SetCurrentScene(name string) error {
	return c.Request("SetCurrentProgramScene", map[string]string{"sceneName": name}, nil)
}

func (c *Client) StartRecording() error { return c.Request("StartRecord", nil, nil) }

func (c *Client) StopRecording() error { return c.Request("StopRecord", nil, nil) }

// Close sends a normal close frame and closes the connection.
func (c *Client) Close() error {
	_ = c.conn.WriteControl(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
		time.Now().Add(time.Second))
	return c.conn.Close()
}

// IsCode reports whether err is a RequestError with the given status code.
func IsCode(err error, code int) bool {
	var re *RequestError
	return errors.As(err, &re) && re.Code == code
}
