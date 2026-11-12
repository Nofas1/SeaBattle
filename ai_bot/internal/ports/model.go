package ports

import (
	"context"
)

type LLMClient interface {
	Chat(ctx context.Context, prompt string) (string, error)
	Shoot(ctx context.Context, field string) (string, error)
	Place(ctx context.Context, field string) (string, error)
}
