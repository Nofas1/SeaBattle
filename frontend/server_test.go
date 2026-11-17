package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/fstest"

	"github.com/gorilla/websocket"
)

func TestFrontendProxiesChatWebSocket(t *testing.T) {
	upgrader := websocket.Upgrader{}
	chatServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ws" {
			http.NotFound(w, r)
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		messageType, message, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if messageType == websocket.TextMessage {
			_ = conn.WriteMessage(websocket.TextMessage, append([]byte("reply: "), message...))
		}
	}))
	defer chatServer.Close()

	target, err := url.Parse(chatServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	frontend := httptest.NewServer(newFrontendHandler(fstest.MapFS{}, target, target))
	defer frontend.Close()

	socketURL := "ws" + frontend.URL[len("http"):] + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(socketURL, nil)
	if err != nil {
		t.Fatalf("dial frontend chat websocket: %v", err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
		t.Fatalf("write chat message: %v", err)
	}
	_, reply, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read chat reply: %v", err)
	}
	if string(reply) != "reply: hello" {
		t.Errorf("reply = %q; want %q", reply, "reply: hello")
	}
}
