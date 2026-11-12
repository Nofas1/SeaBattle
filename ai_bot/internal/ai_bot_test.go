package internal

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"sea_battle/ai_bot/internal/ports"
	"sea_battle/my_types"
)

type placementLLM struct {
	responses []string
	err       error
	prompts   []string
	deadlines []time.Time
}

func (llm *placementLLM) Chat(context.Context, string) (string, error)  { return "", nil }
func (llm *placementLLM) Shoot(context.Context, string) (string, error) { return "", nil }
func (llm *placementLLM) Place(ctx context.Context, field string) (string, error) {
	llm.prompts = append(llm.prompts, field)
	if deadline, ok := ctx.Deadline(); ok {
		llm.deadlines = append(llm.deadlines, deadline)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if llm.err != nil {
		return "", llm.err
	}
	response := llm.responses[0]
	llm.responses = llm.responses[1:]
	return response, nil
}

var _ ports.LLMClient = (*placementLLM)(nil)

func TestParseShotResponse(test *testing.T) {
	tests := []struct {
		name      string
		response  string
		want      my_types.Pair
		wantError bool
	}{
		{name: "valid coordinates", response: " 3\t7\n", want: my_types.Pair{X: 3, Y: 7}},
		{name: "missing coordinate", response: "3", wantError: true},
		{name: "extra text", response: "3 7 shoot", wantError: true},
		{name: "invalid coordinate", response: "x 7", wantError: true},
		{name: "negative coordinate", response: "-1 7", wantError: true},
		{name: "out of bounds", response: "3 10", wantError: true},
	}
	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			got, err := parseShotResponse(testCase.response)
			if (err != nil) != testCase.wantError {
				test.Fatalf("parseShotResponse(%q) error = %v; wantError=%v", testCase.response, err, testCase.wantError)
			}
			if err == nil && got != testCase.want {
				test.Errorf("parseShotResponse(%q) = %+v; want %+v", testCase.response, got, testCase.want)
			}
		})
	}
}

func TestFallbackShotFindsAvailableCell(test *testing.T) {
	field := &my_types.Field{Matrix: make([][]int, my_types.Size)}
	for rowIndex := range field.Matrix {
		field.Matrix[rowIndex] = make([]int, my_types.Size)
		for columnIndex := range field.Matrix[rowIndex] {
			field.Matrix[rowIndex][columnIndex] = my_types.MISSED
		}
	}
	field.Matrix[6][8] = my_types.SHIP

	if shot := fallbackShot(field); shot != (my_types.Pair{X: 6, Y: 8}) {
		test.Errorf("fallbackShot() = %+v; want (6, 8)", shot)
	}
}

func TestFallbackShotRejectsInvalidOrExhaustedField(test *testing.T) {
	if shot := fallbackShot(nil); shot != (my_types.Pair{X: -1, Y: -1}) {
		test.Errorf("fallbackShot(nil) = %+v; want invalid coordinates", shot)
	}
	if shot := fallbackShot(&my_types.Field{Matrix: [][]int{{my_types.EMPTY}}}); shot != (my_types.Pair{X: -1, Y: -1}) {
		test.Errorf("fallbackShot(malformed field) = %+v; want invalid coordinates", shot)
	}

	field := &my_types.Field{Matrix: make([][]int, my_types.Size)}
	for rowIndex := range field.Matrix {
		field.Matrix[rowIndex] = make([]int, my_types.Size)
		for columnIndex := range field.Matrix[rowIndex] {
			field.Matrix[rowIndex][columnIndex] = my_types.MISSED
		}
	}
	if shot := fallbackShot(field); shot != (my_types.Pair{X: -1, Y: -1}) {
		test.Errorf("fallbackShot(exhausted field) = %+v; want invalid coordinates", shot)
	}
}

func TestPlaceRetriesInvalidLLMPlacementsAndChecksField(test *testing.T) {
	field := &my_types.Field{Matrix: make([][]int, my_types.Size)}
	for row := range field.Matrix {
		field.Matrix[row] = make([]int, my_types.Size)
	}
	field.Matrix[0][0] = my_types.SHIP
	llm := &placementLLM{responses: []string{"0 1 0 1", "2 2 0 1"}}
	bot := NewAIBot(slog.New(slog.NewTextHandler(io.Discard, nil)), llm)

	x, y, direction, err := bot.Place(context.Background(), field, 2)
	if err != nil {
		test.Fatalf("Place() error = %v", err)
	}
	if x != 2 || y != 2 || direction != (my_types.Pair{X: 0, Y: 1}) {
		test.Errorf("Place() = %d, %d, %+v; want 2, 2, (0, 1)", x, y, direction)
	}
	if len(llm.prompts) != 2 || llm.prompts[0][:len("Ship size: 2")] != "Ship size: 2" {
		test.Errorf("Place() prompts = %v; want ship size in each prompt", llm.prompts)
	}
	if len(llm.deadlines) == 0 || time.Until(llm.deadlines[0]) < 179*time.Second {
		test.Errorf("Place() LLM timeout = %v; want about three minutes", llm.deadlines)
	}
}

func TestPlaceReturnsErrorInsteadOfRandomPlacementOnLLMFailure(test *testing.T) {
	field := &my_types.Field{Matrix: make([][]int, my_types.Size)}
	for row := range field.Matrix {
		field.Matrix[row] = make([]int, my_types.Size)
	}
	bot := NewAIBot(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		&placementLLM{err: errors.New("provider unavailable")},
	)
	if _, _, _, err := bot.Place(context.Background(), field, 1); err == nil {
		test.Fatal("Place() error = nil; want provider failure")
	}
}

func TestPlacePropagatesCallerCancellation(test *testing.T) {
	field := &my_types.Field{Matrix: make([][]int, my_types.Size)}
	for row := range field.Matrix {
		field.Matrix[row] = make([]int, my_types.Size)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	bot := NewAIBot(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		&placementLLM{err: context.Canceled},
	)
	if _, _, _, err := bot.Place(ctx, field, 1); !errors.Is(err, context.Canceled) {
		test.Errorf("Place() error = %v; want context.Canceled", err)
	}
}

func TestParsePlacementResponseValidatesCoordinatesAndDirection(test *testing.T) {
	tests := []struct {
		response string
		wantErr  bool
	}{
		{response: "1 2 0 1"},
		{response: "10 2 0 1", wantErr: true},
		{response: "1 2 1 1", wantErr: true},
		{response: "1 2 0 0", wantErr: true},
		{response: "1 2 0 -2", wantErr: true},
	}
	for _, testCase := range tests {
		_, _, _, err := parsePlacementResponse(testCase.response)
		if (err != nil) != testCase.wantErr {
			test.Errorf("parsePlacementResponse(%q) error = %v; wantErr=%v", testCase.response, err, testCase.wantErr)
		}
	}
}
