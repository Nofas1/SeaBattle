package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"testing/fstest"

	"github.com/gorilla/websocket"
)

func TestFrontendRoutesCommunityAndAIChatSeparately(t *testing.T) {
	upgrader := websocket.Upgrader{}
	newChatServer := func(path, prefix string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != path {
				http.NotFound(w, r)
				return
			}
			conn, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer conn.Close()
			messageType, message, err := conn.ReadMessage()
			if err == nil && messageType == websocket.TextMessage {
				_ = conn.WriteMessage(websocket.TextMessage, append([]byte(prefix), message...))
			}
		}))
	}
	communityServer := newChatServer("/community-ws", "community: ")
	defer communityServer.Close()
	aiServer := newChatServer("/ws", "ai: ")
	defer aiServer.Close()

	communityTarget, err := url.Parse(communityServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	aiTarget, err := url.Parse(aiServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	frontend := httptest.NewServer(newFrontendHandler(fstest.MapFS{}, communityTarget, communityTarget, aiTarget))
	defer frontend.Close()

	for _, testCase := range []struct {
		path   string
		prefix string
	}{
		{path: "/community-ws?name=Alice", prefix: "community: "},
		{path: "/ws", prefix: "ai: "},
	} {
		socketURL := "ws" + frontend.URL[len("http"):] + testCase.path
		conn, _, err := websocket.DefaultDialer.Dial(socketURL, nil)
		if err != nil {
			t.Fatalf("dial frontend websocket %s: %v", testCase.path, err)
		}
		if err := conn.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
			t.Fatalf("write chat message: %v", err)
		}
		_, reply, err := conn.ReadMessage()
		_ = conn.Close()
		if err != nil {
			t.Fatalf("read chat reply: %v", err)
		}
		if string(reply) != testCase.prefix+"hello" {
			t.Errorf("%s reply = %q; want %q", testCase.path, reply, testCase.prefix+"hello")
		}
	}
}
