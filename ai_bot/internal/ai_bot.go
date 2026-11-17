package internal

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"sea_battle/ai_bot/internal/ports"
	"sea_battle/my_types"
)

const placementTimeout = 3 * time.Minute

type AIBot struct {
	llm    ports.LLMClient
	logger *slog.Logger
}

func NewAIBot(logger *slog.Logger, llm ports.LLMClient) *AIBot {
	return &AIBot{
		llm:    llm,
		logger: logger,
	}
}

func (ab *AIBot) translateMatrix(matrix [][]int) string {
	var res strings.Builder
	for i := 0; i < my_types.Size; i++ {
		for j := 0; j < my_types.Size; j++ {
			res.WriteString(strconv.Itoa(matrix[i][j]) + " ")
		}
		res.WriteString("\n")
	}
	return res.String()
}

func parseShotResponse(response string) (my_types.Pair, error) {
	coordinates := strings.Fields(response)
	if len(coordinates) != 2 {
		return my_types.Pair{}, fmt.Errorf("expected two coordinates, got %d", len(coordinates))
	}
	x, err := strconv.Atoi(coordinates[0])
	if err != nil {
		return my_types.Pair{}, fmt.Errorf("invalid x coordinate: %w", err)
	}
	y, err := strconv.Atoi(coordinates[1])
	if err != nil {
		return my_types.Pair{}, fmt.Errorf("invalid y coordinate: %w", err)
	}
	if x < 0 || x >= my_types.Size || y < 0 || y >= my_types.Size {
		return my_types.Pair{}, fmt.Errorf("coordinates out of bounds: (%d, %d)", x, y)
	}
	return my_types.Pair{X: x, Y: y}, nil
}

func fallbackShot(field *my_types.Field) my_types.Pair {
	if field == nil || len(field.Matrix) != my_types.Size {
		return my_types.Pair{X: -1, Y: -1}
	}
	for rowIndex, row := range field.Matrix {
		if len(row) != my_types.Size {
			return my_types.Pair{X: -1, Y: -1}
		}
		for columnIndex, cell := range row {
			if cell == my_types.EMPTY || cell == my_types.SHIP {
				return my_types.Pair{X: rowIndex, Y: columnIndex}
			}
		}
	}
	return my_types.Pair{X: -1, Y: -1}
}

func parsePlacementResponse(response string) (int, int, my_types.Pair, error) {
	coordinates := strings.Fields(response)
	if len(coordinates) != 4 {
		return 0, 0, my_types.Pair{}, fmt.Errorf("expected four placement values, got %d", len(coordinates))
	}
	values := [4]int{}
	for index, coordinate := range coordinates {
		value, err := strconv.Atoi(coordinate)
		if err != nil {
			return 0, 0, my_types.Pair{}, fmt.Errorf("invalid placement value %q: %w", coordinate, err)
		}
		values[index] = value
	}
	x, y, dx, dy := values[0], values[1], values[2], values[3]
	if x < 0 || x >= my_types.Size || y < 0 || y >= my_types.Size {
		return 0, 0, my_types.Pair{}, fmt.Errorf("placement coordinates out of bounds: (%d, %d)", x, y)
	}
	if (dx == 0) == (dy == 0) || dx < -1 || dx > 1 || dy < -1 || dy > 1 {
		return 0, 0, my_types.Pair{}, fmt.Errorf("invalid placement direction: (%d, %d)", dx, dy)
	}
	return x, y, my_types.Pair{X: dx, Y: dy}, nil
}

func canPlace(field *my_types.Field, shipSize, x, y int, direction my_types.Pair) bool {
	if field == nil || len(field.Matrix) != my_types.Size || shipSize <= 0 ||
		x < 0 || x >= my_types.Size || y < 0 || y >= my_types.Size {
		return false
	}
	if (direction.X == 0) == (direction.Y == 0) ||
		direction.X < -1 || direction.X > 1 || direction.Y < -1 || direction.Y > 1 {
		return false
	}
	for _, row := range field.Matrix {
		if len(row) != my_types.Size {
			return false
		}
	}

	for offset := 0; offset < shipSize; offset++ {
		cellX := x + direction.X*offset
		cellY := y + direction.Y*offset
		if cellX < 0 || cellX >= my_types.Size || cellY < 0 || cellY >= my_types.Size {
			return false
		}
		for neighborX := cellX - 1; neighborX <= cellX+1; neighborX++ {
			for neighborY := cellY - 1; neighborY <= cellY+1; neighborY++ {
				if neighborX >= 0 && neighborX < my_types.Size && neighborY >= 0 && neighborY < my_types.Size &&
					field.Matrix[neighborX][neighborY] == my_types.SHIP {
					return false
				}
			}
		}
	}
	return true
}

func (ab *AIBot) Shoot(field *my_types.Field) my_types.Pair {
	fallback := fallbackShot(field)
	if fallback.X < 0 {
		return fallback
	}
	curr_field := ab.translateMatrix(field.Matrix)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for attempt := 0; attempt < 3; attempt++ {
		text, err := ab.llm.Shoot(ctx, curr_field)
		if err != nil {
			ab.logger.Error("llm shoot failed", "err", err)
			return fallback
		}

		if shot, err := parseShotResponse(text); err == nil {
			return shot
		}
	}
	return fallback
}

func (ab *AIBot) Chat(ctx context.Context, prompt string) (string, error) {
	return ab.llm.Chat(ctx, prompt)
}

func (ab *AIBot) Place(parent context.Context, field *my_types.Field, shipSize int) (int, int, my_types.Pair, error) {
	if field == nil || len(field.Matrix) != my_types.Size {
		return 0, 0, my_types.Pair{}, fmt.Errorf("invalid placement field")
	}
	if shipSize <= 0 || shipSize > my_types.Size {
		return 0, 0, my_types.Pair{}, fmt.Errorf("invalid ship size %d", shipSize)
	}
	for _, row := range field.Matrix {
		if len(row) != my_types.Size {
			return 0, 0, my_types.Pair{}, fmt.Errorf("invalid placement field")
		}
		for _, cell := range row {
			if cell != my_types.EMPTY && cell != my_types.SHIP {
				return 0, 0, my_types.Pair{}, fmt.Errorf("invalid placement field cell %d", cell)
			}
		}
	}
	currField := ab.translateMatrix(field.Matrix)
	ctx, cancel := context.WithTimeout(parent, placementTimeout)
	defer cancel()

	for attempt := 0; attempt < 3; attempt++ {
		promptField := fmt.Sprintf("Ship size: %d\nCurrent field:\n%s", shipSize, currField)
		text, err := ab.llm.Place(ctx, promptField)
		if err != nil {
			ab.logger.Error("llm place failed", "err", err)
			return 0, 0, my_types.Pair{}, fmt.Errorf("request AI placement: %w", err)
		}
		x, y, direction, err := parsePlacementResponse(text)
		if err != nil || !canPlace(field, shipSize, x, y, direction) {
			ab.logger.Warn("AI returned invalid placement", "attempt", attempt+1, "text", text, "error", err)
			continue
		}
		return x, y, direction, nil
	}
	return 0, 0, my_types.Pair{}, fmt.Errorf("AI could not find a valid placement for ship size %d", shipSize)
}

func (ab *AIBot) SetResult(shotRes my_types.ShotResult) {}
