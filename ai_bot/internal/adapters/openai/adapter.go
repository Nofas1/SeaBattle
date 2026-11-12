package openai

import (
	"context"

	// "sea_battle/ai_bot/internal/ports"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/responses"
)

type Adapter struct {
	client openai.Client
	model  openai.Model
}

func NewAdapter(apiKey, baseURL, modelID string) *Adapter {
	return &Adapter{
		client: openai.NewClient(option.WithAPIKey(apiKey), option.WithBaseURL(baseURL)),
		model: openai.Model{
			ID: modelID,
		},
	}
}

func (a *Adapter) Chat(ctx context.Context, prompt string) (string, error) {
	resp, err := a.client.Responses.New(ctx, responses.ResponseNewParams{
		Input: responses.ResponseNewParamsInputUnion{OfString: openai.String(prompt)},
		Model: a.model.ID,
	})
	if err != nil {
		return "", err
	}
	return resp.OutputText(), nil
}

func (a *Adapter) Shoot(ctx context.Context, field string) (string, error) {
	prompt := `You are an AI bot playing the game of Battleship. You are given a 10x10 grid representing the opponent's field. The grid is represented as a string, where each row is separated by a newline character. The cells in the grid can have the following values:
		- 0: Empty (unshot)
		- 1: Ship 
		- 2: Shooted (hit, but not sunk)
		- 3: Missed
		- 4: Sinked
		Your task is to analyze the given field and determine the next best coordinates to shoot at. The coordinates should be in the format "x y", where x is the row number (0-9) and y is the column number (0-9). Please provide only the coordinates without any additional text or explanation.
	` + field

	resp, err := a.client.Responses.New(ctx, responses.ResponseNewParams{
		Input: responses.ResponseNewParamsInputUnion{OfString: openai.String(prompt)},
		Model: a.model.ID,
	})
	if err != nil {
		return "", err
	}
	return resp.OutputText(), nil
}

func (a *Adapter) Place(ctx context.Context, field string) (string, error) {
	prompt := `You are an AI bot playing Battleship. You need to place one ship on your own 10x10 field.
The input contains the ship size and the current field, where 0 is empty and 1 is occupied.
Choose coordinates and a direction so that every cell of this ship is in bounds and none of its cells touches an existing ship, including diagonally.
Return only "x y dx dy": x and y are the starting row and column (0-9), and dx/dy must be one of (1 0), (-1 0), (0 1), or (0 -1).
` + field

	resp, err := a.client.Responses.New(ctx, responses.ResponseNewParams{
		Input: responses.ResponseNewParamsInputUnion{OfString: openai.String(prompt)},
		Model: a.model.ID,
	})
	if err != nil {
		return "", err
	}
	return resp.OutputText(), nil
}
