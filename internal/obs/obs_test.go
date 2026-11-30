package obs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// fakeOBS is an in-process OBS WebSocket v5 server.
type fakeOBS struct {
	password  string
	mu        sync.Mutex
	scenes    []string
	current   string
	recording bool
	requests  []string
}

func (f *fakeOBS) handler(t *testing.T) http.HandlerFunc {
	up := websocket.Upgrader{}
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()

		hello := map[string]any{"rpcVersion": 1, "obsWebSocketVersion": "5.5.0"}
		const salt, challenge = "salt123", "challenge456"
		if f.password != "" {
			hello["authentication"] = map[string]string{"salt": salt, "challenge": challenge}
		}
		conn.WriteJSON(map[string]any{"op": opHello, "d": hello})

		var id struct {
			Op int `json:"op"`
			D  struct {
				RPCVersion     int    `json:"rpcVersion"`
				Authentication string `json:"authentication"`
			} `json:"d"`
		}
		if err := conn.ReadJSON(&id); err != nil || id.Op != opIdentify {
			return
		}
		if f.password != "" && id.D.Authentication != authString(f.password, salt, challenge) {
			conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4009, "Authentication failed"), time.Now().Add(time.Second))
			return
		}
		conn.WriteJSON(map[string]any{"op": opIdentified, "d": map[string]int{"negotiatedRpcVersion": 1}})

		for {
			var req struct {
				Op int `json:"op"`
				D  struct {
					RequestType string            `json:"requestType"`
					RequestID   string            `json:"requestId"`
					RequestData map[string]string `json:"requestData"`
				} `json:"d"`
			}
			if err := conn.ReadJSON(&req); err != nil {
				return
			}
			// An unrelated event and a stray response must be skipped by the client.
			conn.WriteJSON(map[string]any{"op": 5, "d": map[string]any{"eventType": "Noise"}})
			conn.WriteJSON(map[string]any{"op": opRequestResponse, "d": map[string]any{
				"requestType": req.D.RequestType, "requestId": "other",
				"requestStatus": map[string]any{"result": false, "code": 600}}})

			ok, code, data := f.apply(req.D.RequestType, req.D.RequestData)
			conn.WriteJSON(map[string]any{"op": opRequestResponse, "d": map[string]any{
				"requestType":   req.D.RequestType,
				"requestId":     req.D.RequestID,
				"requestStatus": map[string]any{"result": ok, "code": code},
				"responseData":  data,
			}})
		}
	}
}

func (f *fakeOBS) apply(typ string, data map[string]string) (bool, int, any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, typ)
	switch typ {
	case "GetSceneList":
		var s []map[string]any
		for i, n := range f.scenes {
			s = append(s, map[string]any{"sceneName": n, "sceneIndex": i})
		}
		return true, 100, map[string]any{"scenes": s}
	case "CreateScene":
		f.scenes = append(f.scenes, data["sceneName"])
		return true, 100, nil
	case "SetCurrentProgramScene":
		for _, n := range f.scenes {
			if n == data["sceneName"] {
				f.current = n
				return true, 100, nil
			}
		}
		return false, 600, nil
	case "StartRecord":
		if f.recording {
			return false, CodeOutputRunning, nil
		}
		f.recording = true
		return true, 100, nil
	case "StopRecord":
		if !f.recording {
			return false, CodeOutputNotRunning, nil
		}
		f.recording = false
		return true, 100, map[string]string{"outputPath": "x.mkv"}
	}
	return false, 204, nil
}

func start(t *testing.T, f *fakeOBS) string {
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func TestFlow(t *testing.T) {
	f := &fakeOBS{scenes: []string{"Scene", "a/Hades/b"}}
	c, err := Connect(start(t, f), "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	// Substring of another scene name must not count as existing.
	if ok, err := c.SceneExists("Hades"); err != nil || ok {
		t.Fatalf("SceneExists(Hades) = %v, %v", ok, err)
	}
	if err := c.CreateScene("Hades"); err != nil {
		t.Fatal(err)
	}
	if ok, err := c.SceneExists("Hades"); err != nil || !ok {
		t.Fatalf("SceneExists(Hades) after create = %v, %v", ok, err)
	}
	if err := c.SetCurrentScene("Hades"); err != nil {
		t.Fatal(err)
	}
	if err := c.StartRecording(); err != nil {
		t.Fatal(err)
	}
	if err := c.StartRecording(); !IsCode(err, CodeOutputRunning) {
		t.Fatalf("second StartRecording err = %v", err)
	}
	if err := c.StopRecording(); err != nil {
		t.Fatal(err)
	}
	if err := c.SetCurrentScene("missing"); err == nil {
		t.Fatal("expected error switching to missing scene")
	}
	if f.current != "Hades" || f.recording {
		t.Fatalf("state: current=%q recording=%v", f.current, f.recording)
	}
}

func TestAuth(t *testing.T) {
	f := &fakeOBS{password: "hunter2"}
	url := start(t, f)

	if _, err := Connect(url, ""); err == nil || !strings.Contains(err.Error(), "password") {
		t.Fatalf("no password: err = %v", err)
	}
	if _, err := Connect(url, "wrong"); err == nil {
		t.Fatal("wrong password: expected error")
	}
	c, err := Connect(url, "hunter2")
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}
