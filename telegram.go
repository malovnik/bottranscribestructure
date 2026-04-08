package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const telegramAPIBase = "https://api.telegram.org"

type Telegram struct {
	token  string
	client *http.Client
}

func NewTelegram(token string) *Telegram {
	return &Telegram{
		token:  token,
		client: &http.Client{Timeout: 65 * time.Second},
	}
}

// Update represents a Telegram update. Only fields we actually use.
type Update struct {
	UpdateID    int64    `json:"update_id"`
	ChannelPost *Message `json:"channel_post,omitempty"`
}

type Message struct {
	MessageID int64      `json:"message_id"`
	Chat      Chat       `json:"chat"`
	Date      int64      `json:"date"`
	Voice     *Audio     `json:"voice,omitempty"`
	Audio     *Audio     `json:"audio,omitempty"`
	VideoNote *Audio     `json:"video_note,omitempty"`
	Document  *Document  `json:"document,omitempty"`
}

type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type Audio struct {
	FileID       string `json:"file_id"`
	FileUniqueID string `json:"file_unique_id"`
	Duration     int    `json:"duration"`
	MimeType     string `json:"mime_type,omitempty"`
	FileSize     int64  `json:"file_size,omitempty"`
}

type Document struct {
	FileID       string `json:"file_id"`
	FileUniqueID string `json:"file_unique_id"`
	FileName     string `json:"file_name,omitempty"`
	MimeType     string `json:"mime_type,omitempty"`
	FileSize     int64  `json:"file_size,omitempty"`
}

type tgResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
}

// FindAudioFileID returns a Telegram file_id for whichever audio attachment
// the message carries. Returns empty string if the message has no audio.
func (m *Message) FindAudioFileID() string {
	if m == nil {
		return ""
	}
	if m.Voice != nil {
		return m.Voice.FileID
	}
	if m.Audio != nil {
		return m.Audio.FileID
	}
	if m.VideoNote != nil {
		return m.VideoNote.FileID
	}
	if m.Document != nil && isAudioMime(m.Document.MimeType) {
		return m.Document.FileID
	}
	return ""
}

func isAudioMime(mime string) bool {
	if mime == "" {
		return false
	}
	switch mime {
	case "audio/mpeg", "audio/mp3", "audio/mp4", "audio/m4a", "audio/x-m4a",
		"audio/ogg", "audio/opus", "audio/wav", "audio/x-wav", "audio/webm",
		"audio/flac", "audio/aac", "video/mp4", "video/webm":
		return true
	}
	return len(mime) >= 6 && mime[:6] == "audio/"
}

func (t *Telegram) call(ctx context.Context, method string, params map[string]string, out any) error {
	endpoint := fmt.Sprintf("%s/bot%s/%s", telegramAPIBase, t.token, method)
	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("telegram %s: %w", method, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var tg tgResponse
	if err := json.Unmarshal(body, &tg); err != nil {
		return fmt.Errorf("telegram %s: invalid json: %w (%s)", method, err, string(body))
	}
	if !tg.OK {
		return fmt.Errorf("telegram %s: %d %s", method, tg.ErrorCode, tg.Description)
	}
	if out != nil {
		return json.Unmarshal(tg.Result, out)
	}
	return nil
}

func (t *Telegram) GetUpdates(ctx context.Context, offset int64, timeout int) ([]Update, error) {
	params := map[string]string{
		"offset":          strconv.FormatInt(offset, 10),
		"timeout":         strconv.Itoa(timeout),
		"allowed_updates": `["channel_post"]`,
	}
	var updates []Update
	if err := t.call(ctx, "getUpdates", params, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

type fileInfo struct {
	FilePath string `json:"file_path"`
}

func (t *Telegram) DownloadFile(ctx context.Context, fileID string) ([]byte, string, error) {
	var info fileInfo
	if err := t.call(ctx, "getFile", map[string]string{"file_id": fileID}, &info); err != nil {
		return nil, "", err
	}
	if info.FilePath == "" {
		return nil, "", fmt.Errorf("telegram getFile: empty file_path")
	}

	downloadURL := fmt.Sprintf("%s/file/bot%s/%s", telegramAPIBase, t.token, info.FilePath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("telegram download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("telegram download: status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", err
	}
	return data, info.FilePath, nil
}

func (t *Telegram) SendMessage(ctx context.Context, chatID int64, replyTo int64, text string) error {
	params := map[string]string{
		"chat_id":    strconv.FormatInt(chatID, 10),
		"text":       text,
		"parse_mode": "HTML",
		"link_preview_options": `{"is_disabled":true}`,
	}
	if replyTo > 0 {
		params["reply_parameters"] = fmt.Sprintf(`{"message_id":%d,"allow_sending_without_reply":true}`, replyTo)
	}
	return t.call(ctx, "sendMessage", params, nil)
}
