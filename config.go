package main

import (
	"fmt"
	"os"
)

type Config struct {
	TelegramToken string
	DeepgramKey   string
	GeminiKey     string
	GeminiModel   string
	ChunkLimit    int
}

func LoadConfig() (*Config, error) {
	cfg := &Config{
		TelegramToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
		DeepgramKey:   os.Getenv("DEEPGRAM_API_KEY"),
		GeminiKey:     os.Getenv("GEMINI_API_KEY"),
		GeminiModel:   getenv("GEMINI_MODEL", "gemini-3-flash-preview"),
		ChunkLimit:    3900,
	}
	if cfg.TelegramToken == "" {
		return nil, fmt.Errorf("TELEGRAM_BOT_TOKEN is required")
	}
	if cfg.DeepgramKey == "" {
		return nil, fmt.Errorf("DEEPGRAM_API_KEY is required")
	}
	if cfg.GeminiKey == "" {
		return nil, fmt.Errorf("GEMINI_API_KEY is required")
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
