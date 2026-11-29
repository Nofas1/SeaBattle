package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
)

const (
	maxMessageSize = 1024
	maxPlayerName  = 30
)

type Client struct {
	name string
	conn *websocket.Conn
	hub  *Hub
	send chan []byte
}

type Hub struct {
	clients    map[*Client]bool
	broadcast  chan []byte
	register   chan *Client
	deregister chan *Client
}

func NewHub() *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		broadcast:  make(chan []byte, 128),
		register:   make(chan *Client, 128),
		deregister: make(chan *Client, 128),
	}
}

func (h *Hub) Run() {
	for {
		select {
		case client := <-h.register:
			h.addClient(client)
		case client := <-h.deregister:
			h.removeClient(client)
		case message := <-h.broadcast:
			h.broadcastMessage(message)
		}
	}
}

func (h *Hub) broadcastMessage(message []byte) {
	for client := range h.clients {
		select {
		case client.send <- message:
		default:
			h.removeClient(client)
			_ = client.conn.Close()
		}
	}
}

func (h *Hub) addClient(client *Client) {
	if _, ok := h.clients[client]; !ok {
		h.clients[client] = true
	}
}

func (h *Hub) removeClient(client *Client) {
	delete(h.clients, client)
}

func (c *Client) read() {
	defer func() {
		_ = c.conn.Close()
		c.hub.deregister <- c
	}()

	c.conn.SetReadLimit(maxMessageSize)
	if err := c.conn.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		slog.Warn("failed to set websocket read deadline", "player", c.name, "error", err)
		return
	}
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		messageType, data, err := c.conn.ReadMessage()
		if err != nil {
			slog.Debug("websocket connection closed", "player", c.name, "error", err)
			return
		}
		if messageType != websocket.TextMessage {
			slog.Warn("ignoring non-text websocket message", "player", c.name)
			continue
		}
		text := strings.TrimSpace(string(data))
		if text == "" {
			continue
		}
		payload, err := json.Marshal(struct {
			Name string `json:"name"`
			Text string `json:"text"`
		}{Name: c.name, Text: text})
		if err != nil {
			slog.Warn("failed to encode chat message", "player", c.name, "error", err)
			continue
		}
		c.hub.broadcast <- payload
	}
}

const (
	writeWait = 10 * time.Second
	pongWait  = 60 * time.Second
	pingEvery = 45 * time.Second
)

func (c *Client) write() {
	ticker := time.NewTicker(pingEvery)
	defer func() {
		ticker.Stop()
		_ = c.conn.Close()
	}()

	for {
		select {
		case <-ticker.C:
			if err := c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)); err != nil {
				slog.Debug("failed to send websocket ping", "player", c.name, "error", err)
				return
			}
		case message := <-c.send:
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		}
	}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	hub := NewHub()
	go hub.Run()

	mux := http.NewServeMux()
	mux.HandleFunc("/community-ws", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if name == "" {
			name = "anon"
		}
		if utf8.RuneCountInString(name) > maxPlayerName {
			http.Error(w, "name must be at most 30 characters", http.StatusBadRequest)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			slog.Warn("websocket upgrade failed", "remote_addr", r.RemoteAddr, "error", err)
			return
		}

		client := &Client{name: name, conn: conn, hub: hub, send: make(chan []byte, 128)}
		hub.register <- client
		go client.write()
		go client.read()
		slog.Info("websocket client connected", "user", name, "remote_addr", r.RemoteAddr)
	})

	address := envOrDefault("CHAT_URL", "127.0.0.1:8086")
	slog.Info("chat server listening", "address", address)
	if err := http.ListenAndServe(address, mux); err != nil {
		slog.Error("chat server stopped", "error", err)
		os.Exit(1)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
