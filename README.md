# tghttpbot

## Что делает

1. Поднимает Telegram long-polling и сохраняет все входящие сообщения в PostgreSQL в таблицу `messages`:
   - `chat_id`
   - `text` (из `message.text`, а если пусто — из `message.caption`; иначе пустая строка)
   - `is_read=false` при вставке
2. Поднимает HTTP сервер с эндпоинтами:
   - `POST /PostMessage` — отправляет сообщение в Telegram
   - `POST /PostPhoto` — отправляет фотографию в Telegram (multipart/form-data)
   - `POST /GetUnreadMessages` — возвращает непрочитанные сообщения и ставит им `is_read=true`

## Переменные окружения

- `TELEGRAM_BOT_TOKEN` — токен бота
- `DATABASE_URL` — строка подключения к Postgres (например `postgres://user:pass@localhost:5432/dbname?sslmode=disable`)
- `HTTP_ADDR` — адрес HTTP сервера (по умолчанию `:8080`)
- `TELEGRAM_BASE_URL` — base URL Telegram API (по умолчанию `https://api.telegram.org`)

## HTTP API

### `POST /PostMessage`

JSON:
```json
{
  "chat_id": 123456,
  "text": "Привет"
}
```

### `POST /PostPhoto`

multipart/form-data:
- поле `chat_id` (int64)
- файл `photo`

Пример:
```bash
curl -X POST "http://localhost:8080/PostPhoto" ^
  -F "chat_id=123456" ^
  -F "photo=@C:\path\to\photo.jpg"
```

### `POST /GetUnreadMessages`

JSON:
```json
{
  "chat_id": 123456
}
```

Ответ:
```json
{
  "ok": true,
  "messages": [
    { "id": 1, "chat_id": 123456, "text": "hello", "is_read": true, "created_at": "..." }
  ]
}
```

## Запуск

1. Поднимите PostgreSQL и создайте таблицу (можно через код приложения, он делает `CREATE TABLE IF NOT EXISTS`, но `schema.sql` тоже есть).
2. Соберите и запустите:
```bash
go mod tidy
go run .
```

