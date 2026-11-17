package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type BotConfig struct {
	Address          string `yaml:"address"`
	Port             int    `yaml:"port"`
	LLMProvider      string `yaml:"llm_provider"`
	OpenRouterModel  string `yaml:"openrouter_model"`
	OpenRouterURL    string `yaml:"openrouter_url"`
	OpenRouterAPIKey string `yaml:"-"`
	OpenAIAPIKey     string `yaml:"-"`
	OpenAIURL        string `yaml:"openai_url"`
	OpenAIModel      string `yaml:"openai_model"`
}

type Config struct {
	BotCfg BotConfig `yaml:"ai_bot"`
}

func LoadConfig(path string) (*Config, error) {
	file, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err = yaml.Unmarshal(file, &cfg); err != nil {
		return nil, err
	}

	cfg.BotCfg.OpenAIAPIKey = os.Getenv("OPENAI_API_KEY")
	cfg.BotCfg.OpenRouterAPIKey = os.Getenv("OPENROUTER_API_KEY")

	if cfg.BotCfg.LLMProvider == "" {
		cfg.BotCfg.LLMProvider = "openrouter"
	}
	if cfg.BotCfg.OpenRouterModel == "" {
		cfg.BotCfg.OpenRouterModel = "openrouter/free"
	}
	if cfg.BotCfg.OpenRouterURL == "" {
		cfg.BotCfg.OpenRouterURL = "https://openrouter.ai/api/v1"
	}
	if cfg.BotCfg.OpenAIURL == "" {
		cfg.BotCfg.OpenAIURL = "https://api.openai.com/v1"
	}
	if cfg.BotCfg.OpenAIModel == "" {
		cfg.BotCfg.OpenAIModel = "gpt-4o-mini"
	}
	switch cfg.BotCfg.LLMProvider {
	case "openai":
		if cfg.BotCfg.OpenAIAPIKey == "" {
			return nil, fmt.Errorf("OPENAI_API_KEY is required for provider %q", cfg.BotCfg.LLMProvider)
		}
	case "openrouter":
		if cfg.BotCfg.OpenRouterAPIKey == "" {
			return nil, fmt.Errorf("OPENROUTER_API_KEY is required for provider %q", cfg.BotCfg.LLMProvider)
		}
	default:
		return nil, fmt.Errorf("unknown llm_provider %q", cfg.BotCfg.LLMProvider)
	}

	return &cfg, nil
}
