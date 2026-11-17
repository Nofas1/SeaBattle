package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sea_battle/my_types"

	"github.com/gorilla/websocket"
)

type aiHandlerBotStub struct {
	shootCalls  int
	resultCalls int
	placeErr    error
	chatPrompt  string
	chatReply   string
	chatErr     error
}

func (bot *aiHandlerBotStub) Place(_ context.Context, _ *my_types.Field, _ int) (int, int, my_types.Pair, error) {
	return 4, 5, my_types.Pair{X: -1, Y: 0}, bot.placeErr
}

func (bot *aiHandlerBotStub) Shoot(*my_types.Field) my_types.Pair {
	bot.shootCalls++
	return my_types.Pair{X: 2, Y: 3}
}

func (bot *aiHandlerBotStub) SetResult(my_types.ShotResult) {
	bot.resultCalls++
}

func (bot *aiHandlerBotStub) Chat(_ context.Context, prompt string) (string, error) {
	bot.chatPrompt = prompt
	return bot.chatReply, bot.chatErr
}

func newAITestHandler(bot *aiHandlerBotStub) *Handler {
	return NewHandler(bot, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestShootHandler(t *testing.T) {
	bot := &aiHandlerBotStub{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/shoot", strings.NewReader(`{"field":[[0]]}`))
	newAITestHandler(bot).ShootHandler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || bot.shootCalls != 1 || !strings.Contains(recorder.Body.String(), `"X":2`) {
		t.Fatalf("status=%d calls=%d body=%q", recorder.Code, bot.shootCalls, recorder.Body.String())
	}

	badRecorder := httptest.NewRecorder()
	badRequest := httptest.NewRequest(http.MethodPost, "/shoot", strings.NewReader("{"))
	newAITestHandler(&aiHandlerBotStub{}).ShootHandler().ServeHTTP(badRecorder, badRequest)
	if badRecorder.Code != http.StatusBadRequest {
		t.Errorf("invalid JSON status = %d; want %d", badRecorder.Code, http.StatusBadRequest)
	}
}

func TestSetResultHandler(t *testing.T) {
	bot := &aiHandlerBotStub{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/set_result", strings.NewReader("2"))
	newAITestHandler(bot).SetResultHandler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || bot.resultCalls != 1 {
		t.Fatalf("status=%d result calls=%d", recorder.Code, bot.resultCalls)
	}

	badRecorder := httptest.NewRecorder()
	badRequest := httptest.NewRequest(http.MethodPost, "/set_result", strings.NewReader("invalid"))
	newAITestHandler(&aiHandlerBotStub{}).SetResultHandler().ServeHTTP(badRecorder, badRequest)
	if badRecorder.Code != http.StatusBadRequest {
		t.Errorf("invalid JSON status = %d; want %d", badRecorder.Code, http.StatusBadRequest)
	}
}

func TestPlaceHandler(t *testing.T) {
	field := make([][]int, my_types.Size)
	for row := range field {
		field[row] = make([]int, my_types.Size)
	}
	body, err := json.Marshal(struct {
		Field    [][]int `json:"field"`
		ShipSize int     `json:"ship_size"`
	}{Field: field, ShipSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/place", strings.NewReader(string(body)))
	newAITestHandler(&aiHandlerBotStub{}).PlaceHandler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"x":4`) {
		t.Fatalf("status=%d body=%q", recorder.Code, recorder.Body.String())
	}

	failedRecorder := httptest.NewRecorder()
	failedRequest := httptest.NewRequest(http.MethodPost, "/place", strings.NewReader(string(body)))
	newAITestHandler(&aiHandlerBotStub{placeErr: errors.New("LLM unavailable")}).PlaceHandler().ServeHTTP(failedRecorder, failedRequest)
	if failedRecorder.Code != http.StatusBadGateway {
		t.Errorf("placement failure status = %d; want %d", failedRecorder.Code, http.StatusBadGateway)
	}
}

func TestChatHandlerUsesConfiguredBot(t *testing.T) {
	bot := &aiHandlerBotStub{chatReply: "hello from the bot"}
	server := httptest.NewServer(newAITestHandler(bot).ChatHandler())
	defer server.Close()

	socketURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(socketURL, nil)
	if err != nil {
		t.Fatalf("dial chat websocket: %v", err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
		t.Fatalf("write chat message: %v", err)
	}
	_, reply, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read chat reply: %v", err)
	}
	if string(reply) != "hello from the bot" || bot.chatPrompt != "hello" {
		t.Errorf("reply=%q prompt=%q", reply, bot.chatPrompt)
	}
}
