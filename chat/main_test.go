package main

import (
	"testing"
)

func TestHubBroadcastsToEveryClient(t *testing.T) {
	hub := NewHub()
	first := &Client{send: make(chan []byte, 1)}
	second := &Client{send: make(chan []byte, 1)}
	hub.addClient(first)
	hub.addClient(second)
	hub.broadcastMessage([]byte(`{"name":"Alice","text":"hello"}`))

	for name, client := range map[string]*Client{"first": first, "second": second} {
		message := <-client.send
		if string(message) != `{"name":"Alice","text":"hello"}` {
			t.Fatalf("%s received %q", name, message)
		}
	}
}
