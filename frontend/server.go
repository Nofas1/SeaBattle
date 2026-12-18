package main

import (
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
)

//go:embed index.html css/style.css dist\bundle.js
var staticFiles embed.FS

func main() {
	apiURL := envOrDefault("SEABATTLE_API_URL", "http://127.0.0.1:28080")
	target, err := url.Parse(apiURL)
	if err != nil || target.Scheme == "" || target.Host == "" {
		log.Fatal("SEABATTLE_API_URL must be an absolute URL")
	}
	chatURL := envOrDefault("SEABATTLE_CHAT_URL", "http://127.0.0.1:8086")
	chatTarget, err := url.Parse(chatURL)
	if err != nil || chatTarget.Scheme == "" || chatTarget.Host == "" {
		log.Fatal("SEABATTLE_CHAT_URL must be an absolute URL")
	}
	aiChatURL := envOrDefault("SEABATTLE_AI_CHAT_URL", "http://127.0.0.1:8083")
	aiChatTarget, err := url.Parse(aiChatURL)
	if err != nil || aiChatTarget.Scheme == "" || aiChatTarget.Host == "" {
		log.Fatal("SEABATTLE_AI_CHAT_URL must be an absolute URL")
	}
	marketURL := envOrDefault("SEABATTLE_MARKET_URL", "http://127.0.0.1:8085")
	marketTarget, err := url.Parse(marketURL)
	if err != nil || marketTarget.Scheme == "" || marketTarget.Host == "" {
		log.Fatal("SEABATTLE_MARKET_URL must be an absolute URL")
	}

	address := envOrDefault("FRONTEND_URL", "127.0.0.1:9090")
	staticFS, err := fs.Sub(staticFiles, ".")
	if err != nil {
		log.Fatal(err)
	}

	mux := newFrontendHandler(staticFS, target, chatTarget, aiChatTarget, marketTarget)
	log.Printf("SeaBattle frontend listening on http://%s (API: %s, community chat: %s, AI chat: %s, market: %s)",
		address, strings.TrimRight(apiURL, "/"), strings.TrimRight(chatURL, "/"), strings.TrimRight(aiChatURL, "/"),
		strings.TrimRight(marketURL, "/"))
	if err := http.ListenAndServe(address, mux); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func newFrontendHandler(
	staticFS fs.FS,
	apiTarget, chatTarget, aiChatTarget, marketTarget *url.URL,
) http.Handler {
	apiProxy := httputil.NewSingleHostReverseProxy(apiTarget)
	apiProxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		log.Printf("API proxy request failed: %v", err)
		http.Error(w, "API proxy unavailable", http.StatusBadGateway)
	}

	communityChatProxy := httputil.NewSingleHostReverseProxy(chatTarget)
	communityChatProxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		log.Printf("chat proxy request failed: %v", err)
		http.Error(w, "Chat service unavailable", http.StatusBadGateway)
	}
	aiChatProxy := httputil.NewSingleHostReverseProxy(aiChatTarget)
	aiChatProxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		log.Printf("AI chat proxy request failed: %v", err)
		http.Error(w, "AI chat service unavailable", http.StatusBadGateway)
	}
	marketProxy := httputil.NewSingleHostReverseProxy(marketTarget)
	marketProxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		log.Printf("market proxy request failed: %v", err)
		http.Error(w, "Market service unavailable", http.StatusBadGateway)
	}

	mux := http.NewServeMux()
	// возвращать ошибки если запрос не корректен
	mux.Handle("GET /auth/google", apiProxy)
	mux.Handle("GET /auth/google/callback", apiProxy)
	mux.Handle("POST /login", apiProxy)
	mux.Handle("POST /register", apiProxy)
	mux.Handle("GET /verify", apiProxy)
	mux.Handle("POST /bot", apiProxy)
	mux.Handle("GET /community-ws", communityChatProxy)
	mux.Handle("GET /ws", aiChatProxy)
	marketHandler := http.StripPrefix("/market", marketProxy)
	mux.Handle("GET /market/skins", marketHandler)
	mux.Handle("GET /market/me/balance", marketHandler)
	mux.Handle("GET /market/me/inventory", marketHandler)
	mux.Handle("GET /market/me/purchases", marketHandler)
	mux.Handle("POST /market/me/skins/{id}/purchase", marketHandler)
	mux.Handle("GET /", http.FileServer(http.FS(staticFS)))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, staticFS, "index.html")
	})
	return mux
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
