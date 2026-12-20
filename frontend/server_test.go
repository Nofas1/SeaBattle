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
	frontend := httptest.NewServer(newFrontendHandler(fstest.MapFS{}, communityTarget, communityTarget, aiTarget, aiTarget))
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

func TestFrontendRoutesMarketAPIAndPreservesAuthorization(t *testing.T) {
	marketServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/me/balance" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			http.Error(w, "authorization header was not forwarded", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer marketServer.Close()

	marketTarget, err := url.Parse(marketServer.URL)
	if err != nil {
		t.Fatal(err)
	}
	frontend := httptest.NewServer(newFrontendHandler(
		fstest.MapFS{}, marketTarget, marketTarget, marketTarget, marketTarget,
	))
	defer frontend.Close()

	request, err := http.NewRequest(http.MethodGet, frontend.URL+"/market/me/balance", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer test-token")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Errorf("close response body: %v", err)
		}
	}()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusNoContent)
	}
}
