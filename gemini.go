package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const geminiBaseURL = "https://generativelanguage.googleapis.com/v1beta/models"

type Gemini struct {
	apiKey string
	model  string
	client *http.Client
}

func NewGemini(apiKey, model string) *Gemini {
	return &Gemini{
		apiKey: apiKey,
		model:  model,
		client: &http.Client{Timeout: 3 * time.Minute},
	}
}

type geminiPart struct {
	Text string `json:"text"`
}
type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}
type geminiRequest struct {
	Contents          []geminiContent `json:"contents"`
	SystemInstruction *geminiContent  `json:"systemInstruction,omitempty"`
	GenerationConfig  map[string]any  `json:"generationConfig,omitempty"`
}
type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

const structurePrompt = `Ты — редактор-структуровщик. Тебе дают стенограмму устной речи (транскрипт аудио). Твоя задача — привести её в читабельную логическую структуру, НЕ МЕНЯЯ СМЫСЛ и НЕ УДАЛЯЯ содержание.

Правила:
1. Сохрани ВСЁ содержание — ни одна мысль не должна пропасть.
2. Разбей текст на логические блоки с заголовками.
3. Заголовки оформи ВЕРХНИМ РЕГИСТРОМ и отдели пустыми строками сверху и снизу.
4. Внутри блоков используй короткие абзацы.
5. Перечисления оформляй маркерами "• " в начале строки.
6. Важные фразы, термины, ключевые тезисы выделяй через **двойные звёздочки** (markdown-bold).
7. НЕ используй HTML-теги, НЕ используй # markdown-заголовки, НЕ добавляй преамбулу и выводы от себя.
8. Отвечай на том же языке, на котором написан транскрипт.
9. Не пиши вступительных фраз вроде "Вот структурированная версия". Сразу начинай с первого заголовка.`

// Structure takes a raw transcript and returns a restructured version
// with the same meaning but readable formatting.
func (g *Gemini) Structure(ctx context.Context, transcript string) (string, error) {
	if transcript == "" {
		return "", fmt.Errorf("gemini: empty transcript")
	}

	reqBody := geminiRequest{
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{{Text: structurePrompt}},
		},
		Contents: []geminiContent{
			{
				Role:  "user",
				Parts: []geminiPart{{Text: transcript}},
			},
		},
		GenerationConfig: map[string]any{
			"temperature":     0.3,
			"topP":            0.95,
			"maxOutputTokens": 16384,
		},
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/%s:generateContent?key=%s", geminiBaseURL, g.model, g.apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := g.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("gemini request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var gr geminiResponse
	if err := json.Unmarshal(body, &gr); err != nil {
		return "", fmt.Errorf("gemini: invalid json: %w (%s)", err, truncate(string(body), 300))
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gemini status %d: %s", resp.StatusCode, gr.Error.Message)
	}
	if gr.PromptFeedback.BlockReason != "" {
		return "", fmt.Errorf("gemini blocked: %s", gr.PromptFeedback.BlockReason)
	}
	if len(gr.Candidates) == 0 || len(gr.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("gemini: empty response")
	}

	var out bytes.Buffer
	for _, p := range gr.Candidates[0].Content.Parts {
		out.WriteString(p.Text)
	}
	return out.String(), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
