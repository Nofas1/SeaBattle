package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig(test *testing.T) {
	test.Setenv("OPENROUTER_API_KEY", "test-key")
	path := filepath.Join(test.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("ai_bot:\n  address: 127.0.0.1\n  port: 8083\n  openrouter_api_key: yaml-key\n"), 0600); err != nil {
		test.Fatalf("write config: %v", err)
	}
	config, err := LoadConfig(path)
	if err != nil || config.BotCfg.Address != "127.0.0.1" || config.BotCfg.Port != 8083 ||
		config.BotCfg.OpenRouterURL != "https://openrouter.ai/api/v1" ||
		config.BotCfg.OpenRouterAPIKey != "test-key" {
		test.Fatalf("LoadConfig() = %+v, %v", config, err)
	}
}

func TestLoadConfigSupportsOpenAIWithEnvironmentKey(test *testing.T) {
	test.Setenv("OPENAI_API_KEY", "openai-test-key")
	path := filepath.Join(test.TempDir(), "openai.yaml")
	if err := os.WriteFile(path, []byte("ai_bot:\n  llm_provider: openai\n"), 0600); err != nil {
		test.Fatalf("write config: %v", err)
	}
	config, err := LoadConfig(path)
	if err != nil {
		test.Fatalf("LoadConfig() error = %v", err)
	}
	if config.BotCfg.OpenAIAPIKey != "openai-test-key" ||
		config.BotCfg.OpenAIURL != "https://api.openai.com/v1" ||
		config.BotCfg.OpenAIModel != "gpt-4o-mini" {
		test.Errorf("OpenAI config = %+v; key and defaults were not loaded", config.BotCfg)
	}
}

func TestLoadConfigRejectsMissingAndInvalidFiles(test *testing.T) {
	if _, err := LoadConfig(filepath.Join(test.TempDir(), "missing.yaml")); err == nil {
		test.Error("LoadConfig() accepted a missing file")
	}
	path := filepath.Join(test.TempDir(), "invalid.yaml")
	if err := os.WriteFile(path, []byte("ai_bot: ["), 0600); err != nil {
		test.Fatalf("write config: %v", err)
	}
	if _, err := LoadConfig(path); err == nil {
		test.Error("LoadConfig() accepted invalid YAML")
	}
}
