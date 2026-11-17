package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sea_battle/ai_bot/config"
	"sea_battle/ai_bot/internal"
	"sea_battle/ai_bot/internal/adapters/openai"
	"sea_battle/ai_bot/internal/ports"
	"sea_battle/my_types"
	"time"

	"github.com/gorilla/websocket"
)

type Bot interface {
	Place(context.Context, *my_types.Field, int) (int, int, my_types.Pair, error)
	Shoot(*my_types.Field) my_types.Pair
	SetResult(my_types.ShotResult)
	Chat(context.Context, string) (string, error)
}

type Handler struct {
	bot    Bot
	logger *slog.Logger
}

func NewHandler(bot Bot, logger *slog.Logger) *Handler {
	return &Handler{bot: bot, logger: logger}
}

func (h *Handler) ShootHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var field my_types.Field
		err := json.NewDecoder(r.Body).Decode(&field)
		if err != nil {
			h.logger.Error(
				"failed to decode field",
				"source", "ai_bot",
				"error", err,
			)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		shot := h.bot.Shoot(&field)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(shot); err != nil {
			h.logger.Error("failed to encode shot response", "error", err)
		}
	}
}

func (h *Handler) SetResultHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var res my_types.ShotResult
		err := json.NewDecoder(r.Body).Decode(&res)
		if err != nil {
			h.logger.Error(
				"failed to decode shot result",
				"source", "ai_bot",
				"error", err,
			)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		h.bot.SetResult(res)
		w.WriteHeader(http.StatusOK)
	}
}

func (h *Handler) PlaceHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var req struct {
			Field    [][]int `json:"field"`
			ShipSize int     `json:"ship_size"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			h.logger.Error("failed to decode place request", "error", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		type PlaceResponse struct {
			X   int           `json:"x"`
			Y   int           `json:"y"`
			Dir my_types.Pair `json:"dir"`
		}

		x, y, dir, err := h.bot.Place(r.Context(), &my_types.Field{Matrix: req.Field}, req.ShipSize)
		if err != nil {
			h.logger.Error("AI placement failed", "ship_size", req.ShipSize, "error", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		h.logger.Info(
			"chosen coordinates",
			"source", "ai_bot",
			"x", x,
			"y", y,
			"direction", dir,
		)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(PlaceResponse{X: x, Y: y, Dir: dir}); err != nil {
			h.logger.Error("failed to encode placement response", "error", err)
		}
	}
}

func (h *Handler) HealthHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
}

func selectProvider(cfg *config.Config, logger *slog.Logger) (ports.LLMClient, error) {
	switch cfg.BotCfg.LLMProvider {
	case "", "openrouter":
		logger.Info("LLM provider selected", "provider", "openrouter", "model", cfg.BotCfg.OpenRouterModel)
		return openai.NewAdapter(
			cfg.BotCfg.OpenRouterAPIKey,
			cfg.BotCfg.OpenRouterURL,
			cfg.BotCfg.OpenRouterModel,
		), nil

	case "openai":
		logger.Info("LLM provider selected", "provider", "openai")
		return openai.NewAdapter(cfg.BotCfg.OpenAIAPIKey, cfg.BotCfg.OpenAIURL, cfg.BotCfg.OpenAIModel), nil

	default:
		return nil, fmt.Errorf("unknown LLM provider %q", cfg.BotCfg.LLMProvider)
	}
}

func (h *Handler) ChatHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			h.logger.Error("failed to upgrade chat connection", "error", err)
			return
		}
		defer conn.Close()
		conn.SetReadLimit(4096)

		for {
			msgType, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if msgType != websocket.TextMessage {
				continue
			}
			ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
			resp, err := h.bot.Chat(ctx, string(msg))
			cancel()
			if err != nil {
				h.logger.Error("failed to generate chat response", "error", err)
				if writeErr := conn.WriteMessage(websocket.TextMessage, []byte("Sorry, chat is temporarily unavailable.")); writeErr != nil {
					h.logger.Error("failed to write chat error response", "error", writeErr)
					return
				}
				continue
			}
			if err := conn.WriteMessage(websocket.TextMessage, []byte(resp)); err != nil {
				h.logger.Error("failed to write chat response", "error", err)
				return
			}
		}
	}
}

func main() {
	var cfg_path string
	var logLevel string
	flag.StringVar(&cfg_path, "config", "config.yaml", "config path")
	flag.StringVar(&logLevel, "log", "info", "log level: debug, info, warn, error")
	flag.Parse()
	cfg, err := config.LoadConfig(cfg_path)
	if err != nil {
		panic(err)
	}

	var level slog.Level
	switch logLevel {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: level,
	}))

	provider, err := selectProvider(cfg, logger)
	if err != nil {
		logger.Error("failed to select LLM provider", "error", err)
		os.Exit(1)
	}

	var bot Bot = internal.NewAIBot(logger, provider)
	h := NewHandler(bot, logger)

	http.HandleFunc("/shoot", h.ShootHandler())
	http.HandleFunc("/set_result", h.SetResultHandler())
	http.HandleFunc("/place", h.PlaceHandler())
	http.HandleFunc("/health", h.HealthHandler())
	http.HandleFunc("/ws", h.ChatHandler())

	logger.Info("Listening on", "Adr", cfg.BotCfg.Address, "Port", cfg.BotCfg.Port)
	err = http.ListenAndServe(fmt.Sprintf("%s:%d", cfg.BotCfg.Address, cfg.BotCfg.Port), nil)
	fmt.Println(err)
}
