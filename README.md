# bottranscribestructure

Telegram-бот на Go, который работает в каналах и:

1. **Транскрибирует** голосовые, аудио, кружочки и аудио-файлы через **Deepgram Nova-3** с автодетектом языка
2. **Структурирует** транскрипт через **Gemini 3 Flash Preview** — тот же смысл, но в читаемом виде с заголовками, буллетами и выделенными хайлайтами
3. **Отправляет ответ в тот же канал** реплаем на исходное аудио, при необходимости дробя длинные сообщения на части (лимит 3900 символов на сообщение)

## Как это работает

Бот добавляется в канал админом, подписывается через long-polling только на `channel_post` (личные чаты и группы игнорируются). Когда в канале появляется пост с аудио:

```
аудио → Deepgram Nova-3 → транскрипт
                              ├─→ <b>📝 Транскрипт 1/N</b> (реплай в канал)
                              └─→ Gemini 3 Flash → структура → <b>🧭 Структура 1/N</b> (реплай в канал)
```

- Транскрипт отправляется сырым текстом, HTML-escape всех спецсимволов
- Структура берётся у Gemini в markdown-стиле (`**bold**`, `•` буллеты, заголовки ВЕРХНИМ РЕГИСТРОМ), потом конвертируется в Telegram HTML (`<b>…</b>`) с гарантией, что никакие HTML-инъекции из модели не пройдут
- Длинные тексты режутся по границам абзацев / предложений / слов. При разбиении незакрытые `<b>` теги автоматически балансируются, чтобы Telegram не отбрил сообщение за битую разметку

## Установка и деплой на Railway

### 1. Получи ключи

- **Telegram Bot Token** — создай бота у [@BotFather](https://t.me/BotFather), скопируй токен
- **Deepgram API Key** — зарегистрируйся на [deepgram.com](https://deepgram.com), получи ключ (есть бесплатный тир)
- **Gemini API Key** — получи в [Google AI Studio](https://aistudio.google.com/apikey)

### 2. Настрой бота в BotFather

У бота в канале `channel_post` через long-polling приходят только если **выключен privacy mode** и **включён приём постов из каналов**. Самый надёжный способ — через BotFather:

```
/mybots → <твой бот> → Bot Settings → Group Privacy → Turn off
```

Затем добавь бота **админом в свой канал** с правом «отправлять сообщения» (этого достаточно).

### 3. Деплой на Railway

```bash
# в папке проекта
railway init
railway up
```

Или через UI Railway: New Project → Deploy from GitHub repo → выбери форк этого репозитория.

### 4. Пропиши переменные окружения в Railway

| Переменная | Значение |
|---|---|
| `TELEGRAM_BOT_TOKEN` | Токен от @BotFather |
| `DEEPGRAM_API_KEY` | Ключ Deepgram |
| `GEMINI_API_KEY` | Ключ Google AI Studio |
| `GEMINI_MODEL` | (опционально) `gemini-3-flash-preview` по умолчанию |

После сохранения переменных Railway автоматически передеплоит сервис.

### 5. Health check

Если Railway задаёт `PORT`, бот поднимает HTTP-сервер с эндпоинтом `/health` — можно настроить healthcheck в Railway на этот путь. Если `PORT` не установлен, HTTP-сервер не поднимается и бот работает как чистый worker.

## Локальный запуск

```bash
cp .env.example .env
# заполни ключи
export $(cat .env | xargs)
go run .
```

Или через Docker:

```bash
docker build -t bottranscribestructure .
docker run --rm \
  -e TELEGRAM_BOT_TOKEN=... \
  -e DEEPGRAM_API_KEY=... \
  -e GEMINI_API_KEY=... \
  bottranscribestructure
```

## Структура проекта

```
bottranscribestructure/
├── main.go          # entry point, long-polling loop, health server
├── config.go        # загрузка env
├── telegram.go      # Telegram Bot API (getUpdates, getFile, sendMessage)
├── deepgram.go      # Deepgram REST клиент (nova-3 + detect_language)
├── gemini.go        # Gemini REST клиент (generateContent)
├── handler.go       # бизнес-логика: скачать → транскрибировать → структурировать → отправить
├── splitter.go      # разбиение длинного текста на Telegram-совместимые куски
├── format.go        # HTML-escape + конверсия **bold** → <b>
├── Dockerfile       # multi-stage Alpine build
├── railway.toml     # конфиг Railway
└── README.md
```

## Техстек

- **Go 1.25** — чистый stdlib, **нулевые внешние зависимости** (`go.mod` пустой)
- **Deepgram Nova-3** — транскрипция с автодетектом языка
- **Gemini 3 Flash Preview** — структурирование текста
- **Telegram Bot API** через long-polling (`allowed_updates=["channel_post"]`)
- **Railway** — деплой в один клик

## Особенности

- **Zero-dependency** — `go.mod` без единого import'а, все API-клиенты написаны на stdlib `net/http` и `encoding/json`. Образ получается ~10 МБ
- **Безопасность HTML** — вывод Gemini никогда не вставляется в Telegram сырым: сначала escape всего текста, потом регуляркой восстанавливаются только `<b>` теги из `**…**`. Injection невозможен
- **Graceful shutdown** по SIGINT/SIGTERM
- **Exponential backoff** при ошибках long-polling (1s → 30s)
- **Панели горутин** — каждый пост обрабатывается в своей горутине с recover, так что ошибка одного поста не роняет бот
- **Алгоритм сплита** идёт от лучших границ к худшим: `\n\n` → `\n` → `. ` / `! ` / `? ` → ` ` → raw cut. Минимум 1/3 лимита гарантировано заполняется, иначе fallback на следующий уровень

## Лицензия

MIT
