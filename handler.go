package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
)

type Handler struct {
	cfg      *Config
	tg       *Telegram
	deepgram *Deepgram
	gemini   *Gemini
}

func NewHandler(cfg *Config, tg *Telegram, dg *Deepgram, gm *Gemini) *Handler {
	return &Handler{cfg: cfg, tg: tg, deepgram: dg, gemini: gm}
}

// HandleChannelPost processes a single channel post. It only reacts to posts
// that carry audio; text-only posts are ignored silently.
func (h *Handler) HandleChannelPost(ctx context.Context, msg *Message) {
	fileID := msg.FindAudioFileID()
	if fileID == "" {
		return
	}

	log.Printf("channel_post %d in chat %d: downloading audio %s", msg.MessageID, msg.Chat.ID, fileID)

	downloadCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	audio, path, err := h.tg.DownloadFile(downloadCtx, fileID)
	if err != nil {
		h.replyError(ctx, msg, "Не удалось скачать аудио", err)
		return
	}
	log.Printf("channel_post %d: downloaded %d bytes from %s", msg.MessageID, len(audio), path)

	mime := mimeFromMessage(msg)
	transcribeCtx, cancel2 := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel2()
	transcript, lang, err := h.deepgram.Transcribe(transcribeCtx, audio, mime)
	if err != nil {
		h.replyError(ctx, msg, "Ошибка транскрипции Deepgram", err)
		return
	}
	transcript = strings.TrimSpace(transcript)
	if transcript == "" {
		h.replyError(ctx, msg, "Пустая транскрипция", fmt.Errorf("deepgram returned no text"))
		return
	}
	log.Printf("channel_post %d: transcript %d chars, lang=%q", msg.MessageID, len(transcript), lang)

	if err := h.sendTranscript(ctx, msg, transcript, lang); err != nil {
		log.Printf("send transcript failed: %v", err)
		return
	}

	structureCtx, cancel3 := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel3()
	structured, err := h.gemini.Structure(structureCtx, transcript)
	if err != nil {
		h.replyError(ctx, msg, "Ошибка структурирования Gemini", err)
		return
	}
	structured = strings.TrimSpace(structured)
	log.Printf("channel_post %d: structured %d chars", msg.MessageID, len(structured))

	if err := h.sendStructured(ctx, msg, structured); err != nil {
		log.Printf("send structured failed: %v", err)
	}
}

func (h *Handler) sendTranscript(ctx context.Context, msg *Message, transcript, lang string) error {
	chunks := SplitForTelegram(transcript, h.cfg.ChunkLimit-120)
	total := len(chunks)
	langSuffix := ""
	if lang != "" {
		langSuffix = fmt.Sprintf(" · %s", EscapeHTML(lang))
	}

	for i, chunk := range chunks {
		header := fmt.Sprintf("<b>📝 Транскрипт %d/%d</b>%s\n\n", i+1, total, langSuffix)
		body := EscapeHTML(chunk)
		text := header + body
		if err := h.tg.SendMessage(ctx, msg.Chat.ID, msg.MessageID, text); err != nil {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

func (h *Handler) sendStructured(ctx context.Context, msg *Message, structured string) error {
	formatted := FormatStructured(structured)
	chunks := SplitForTelegram(formatted, h.cfg.ChunkLimit-120)
	total := len(chunks)

	for i, chunk := range chunks {
		chunk = balanceBoldTags(chunk)
		header := fmt.Sprintf("<b>🧭 Структура %d/%d</b>\n\n", i+1, total)
		if err := h.tg.SendMessage(ctx, msg.Chat.ID, msg.MessageID, header+chunk); err != nil {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
	return nil
}

func (h *Handler) replyError(ctx context.Context, msg *Message, prefix string, err error) {
	log.Printf("handler error: %s: %v", prefix, err)
	text := fmt.Sprintf("<b>⚠️ %s</b>\n\n<code>%s</code>", EscapeHTML(prefix), EscapeHTML(truncate(err.Error(), 500)))
	if sendErr := h.tg.SendMessage(ctx, msg.Chat.ID, msg.MessageID, text); sendErr != nil {
		log.Printf("failed to send error reply: %v", sendErr)
	}
}

func mimeFromMessage(msg *Message) string {
	if msg.Voice != nil && msg.Voice.MimeType != "" {
		return msg.Voice.MimeType
	}
	if msg.Audio != nil && msg.Audio.MimeType != "" {
		return msg.Audio.MimeType
	}
	if msg.VideoNote != nil && msg.VideoNote.MimeType != "" {
		return msg.VideoNote.MimeType
	}
	if msg.Document != nil && msg.Document.MimeType != "" {
		return msg.Document.MimeType
	}
	if msg.Voice != nil {
		return "audio/ogg"
	}
	if msg.VideoNote != nil {
		return "video/mp4"
	}
	return "application/octet-stream"
}

// balanceBoldTags ensures every <b> has a closing </b> within the chunk.
// If a chunk ends with an unclosed <b>, append </b>. If it starts with an
// orphan </b>, prepend <b>. This keeps HTML valid after text splitting.
func balanceBoldTags(chunk string) string {
	opens := strings.Count(chunk, "<b>")
	closes := strings.Count(chunk, "</b>")
	for closes < opens {
		chunk += "</b>"
		closes++
	}
	for opens < closes {
		chunk = "<b>" + chunk
		opens++
	}
	return chunk
}
