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

const deepgramURL = "https://api.deepgram.com/v1/listen?model=nova-3&detect_language=true&smart_format=true&punctuate=true"

type Deepgram struct {
	apiKey string
	client *http.Client
}

func NewDeepgram(apiKey string) *Deepgram {
	return &Deepgram{
		apiKey: apiKey,
		client: &http.Client{Timeout: 5 * time.Minute},
	}
}

type deepgramResponse struct {
	Results struct {
		Channels []struct {
			DetectedLanguage string `json:"detected_language,omitempty"`
			Alternatives     []struct {
				Transcript string  `json:"transcript"`
				Confidence float64 `json:"confidence"`
			} `json:"alternatives"`
		} `json:"channels"`
	} `json:"results"`
}

// Transcribe sends raw audio bytes to Deepgram and returns the best transcript
// plus the detected language code (empty if not reported).
func (d *Deepgram) Transcribe(ctx context.Context, audio []byte, mimeType string) (string, string, error) {
	if len(audio) == 0 {
		return "", "", fmt.Errorf("deepgram: empty audio")
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, deepgramURL, bytes.NewReader(audio))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Token "+d.apiKey)
	req.Header.Set("Content-Type", mimeType)

	resp, err := d.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("deepgram request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("deepgram status %d: %s", resp.StatusCode, string(body))
	}

	var dg deepgramResponse
	if err := json.Unmarshal(body, &dg); err != nil {
		return "", "", fmt.Errorf("deepgram: invalid json: %w", err)
	}
	if len(dg.Results.Channels) == 0 || len(dg.Results.Channels[0].Alternatives) == 0 {
		return "", "", fmt.Errorf("deepgram: empty result")
	}

	ch := dg.Results.Channels[0]
	return ch.Alternatives[0].Transcript, ch.DetectedLanguage, nil
}
