# 1C Buddy (Go)

Шлюз для платформы **1С:Напарник** (`https://code.1c.ai`), переписанный на Go.
Один бинарник предоставляет три сервиса: **веб-чат**, **OpenAI-совместимый API** и **MCP-сервер**.
Каждый доступен одновременно по HTTP и WebSocket (кроме stdio — отдельный режим).

---

## Содержание

1. [Архитектура](#архитектура)
2. [Сборка и запуск](#сборка-и-запуск)
3. [Конфигурация](#конфигурация)
4. [Сервис 1 — Веб-чат](#сервис-1--веб-чат)
5. [Сервис 2 — OpenAI-совместимый API](#сервис-2--openai-совместимый-api)
6. [Сервис 3 — MCP-сервер](#сервис-3--mcp-сервер)
7. [Режим MCP stdio](#режим-mcp-stdio)
8. [Примеры](#примеры)
9. [Структура исходников](#структура-исходников)

---

## Архитектура

```
┌─────────────────────────────────────────────────────────┐
│                     1C Buddy (Go)                       │
│                                                         │
│  ┌──────────────┐  ┌──────────────┐  ┌───────────────┐ │
│  │  Веб-чат     │  │  OpenAI API  │  │  MCP-сервер   │ │
│  │  /chat       │  │  /v1/*       │  │  /mcp         │ │
│  └──────┬───────┘  └──────┬───────┘  └───────┬───────┘ │
│         │ WS              │ WS+SSE           │ WS+HTTP  │
│         └────────┬────────┴──────────────────┘          │
│                  ▼                                      │
│         internal/onec (клиент 1С:Напарник)              │
│                  ▼                                      │
│          https://code.1c.ai                             │
└─────────────────────────────────────────────────────────┘
```

**Транспорт:** WebSocket — основной для всех сервисов. HTTP/SSE — для совместимости со стандартными клиентами.

---

## Сборка и запуск

### Требования

- Go 1.26+
- Токен 1С:Напарник (`ONEC_AI_TOKEN`)
- Доступ к `https://code.1c.ai`

### Сборка

```bash
cd go
go build -o 1c-buddy .
```

### Запуск

```bash
# HTTP-режим: веб-чат + OpenAI API + MCP HTTP/WS
./1c-buddy http [--host 0.0.0.0] [--port 6002]

# MCP поверх stdio (для IDE)
./1c-buddy mcp-stdio
```

> Порядок аргументов свободный: `http --port 6002` и `--port 6002 http` работают одинаково.

### .env файл

При запуске автоматически загружается `.env` из текущей директории, директории бинарника или его родителя. Пример:

```env
ONEC_AI_TOKEN=ваш_токен
OPENAI_COMPAT_API_KEY=любой_ключ
PORT=6002
```

Переменные окружения ОС имеют приоритет над `.env`.

---

## Конфигурация

| Переменная | По умолчанию | Описание |
|---|---|---|
| `ONEC_AI_TOKEN` | — | **Обязательно.** Токен 1С:Напарник для доступа к `code.1c.ai`. |
| `ONEC_AI_BASE_URL` | `https://code.1c.ai` | Базовый URL API 1С:Напарник. |
| `ONEC_AI_TIMEOUT` | `30` | Таймаут запросов к апстриму (сек). |
| `ONEC_AI_SKILL_NAME` | `custom` | Имя навыка для API. |
| `ONEC_AI_UI_LANGUAGE` | `russian` | Язык ответов. |
| `ONEC_AI_PROGRAMMING_LANGUAGE` | `""` | Язык программирования по умолчанию. |
| `ONEC_AI_SCRIPT_LANGUAGE` | `""` | Язык скриптов по умолчанию. |
| `DEFAULT_SSL_VERSION` | `""` | Версия БСП по умолчанию. |
| `DEFAULT_1C_CONFIGURATION` | `""` | Конфигурация 1С по умолчанию. |
| `MAX_ACTIVE_SESSIONS` | `300` | Макс. сессий одновременно. |
| `SESSION_TTL` | `3600` | Время жизни сессии (сек). |
| `MCP_TOOL_INPUT_MIN_LENGTH` | `4` | Мин. длина аргумента инструмента. |
| `MCP_TOOL_INPUT_MAX_LENGTH` | `100000` | Макс. длина аргумента инструмента. |
| `MCP_TOOL_CALL_MODE` | `direct` | Режим вызова тулколов (`direct`/`mapping`/`auto`). |
| `ONEC_AI_INPUT_MAX_LENGTH` | `100000` | Лимит входных данных для апстрима. |
| `SSL_VERIFY` | `true` | Проверка TLS-сертификатов апстрима. |
| `LOG_REQUEST_BODY_MAX_LENGTH` | `40000` | Макс. длина логируемого тела запроса. |
| `MAX_ATTACHED_FILES_SIZE_KB` | `100` | Лимит вложений в чате (КБ). |
| `CHAT_CUSTOM_INSTRUCTIONS_ENABLED` | `false` | Разрешить кастомные инструкции в чате. |
| `CHAT_CUSTOM_INSTRUCTIONS_MAX_LENGTH` | `4000` | Макс. длина кастомных инструкций. |
| `CHAT_CUSTOM_MCP_ENABLED` | `false` | Разрешить подключаемые MCP-серверы в чате. |
| `CHAT_CUSTOM_MCP_MAX_SERVERS` | `10` | Макс. подключаемых MCP-серверов. |
| `CHAT_CUSTOM_MCP_MAX_TOOLS_PER_SERVER` | `100` | Макс. инструментов на MCP-сервер. |
| `OPENAI_COMPAT_API_KEY` | `""` | Ключ доступа к OpenAI API (включает API при задании). |
| `PUBLIC_MODEL_ID` | `1c-buddy` | ID модели в `/v1/models`. |
| `HOST` | `0.0.0.0` | Адрес привязки. |
| `PORT` | `6002` | Порт. |
| `HTTPS_PROXY` / `NO_PROXY` | `""` | Прокси исходящих запросов. |
| `SSL_CERT_FILE` / `SSL_CERT_DIR` | `""` | Кастомные CA-сертификаты. |

---

## Сервис 1 — Веб-чат

Браузерный UI для общения с 1С:Напарник. Стриминг ответов через WebSocket.

### WebSocket — `ws://<host>/chat/ws`

Основной транспорт. Клиент шлёт JSON-запрос, сервер стримит события.

**Запрос клиента:**

```json
{
  "message": "Как прочитать значение реквизита?",
  "conversation_id": "",
  "create_new_session": true,
  "programming_language": "BSL",
  "workspace_instructions": "",
  "mcp_config": null,
  "active_mcp_mapping": null,
  "active_mcp_find_mapping": null
}
```

Поля:
- `message` — текст сообщения (обязательно).
- `conversation_id` — ID сессии. Пустая строка = создать новую.
- `create_new_session` — принудительно создать новую сессию.
- `programming_language` — язык программирования (`BSL`, `SQL`, `JSON`, `HTTP`).
- `workspace_instructions` — кастомные инструкции (если включены).
- `mcp_config` — конфигурация подключаемых MCP-серверов (если включены).
- `active_mcp_mapping` / `active_mcp_find_mapping` — маппинг MCP-инструментов.

**События сервера:**

| Тип | Поля | Описание |
|---|---|---|
| `meta` | `conversation_id` | ID сессии (первое сообщение). |
| `delta` | `text`, `message_id` | Инкрементальный кусок ответа. |
| `reasoning` | `text` | Инкрементальный кусок рассуждения модели. |
| `tool_call` | `tool_call_id`, `tool_name`, `request_markdown` | Вызов инструмента. |
| `tool_result` | `tool_call_id`, `tool_name`, `response_markdown`, `response_details`, `hide_after` | Результат инструмента. |
| `tool_followup` | `tool_call_id`, `text` | Уточняющий текст после инструмента. |
| `tokens` | `prompt_tokens`, `completion_tokens`, `total_tokens` | Статистика токенов. |
| `done` | — | Конец потока. |
| `error` | `message` | Ошибка. |

### HTTP-эндпоинты

| Метод | Путь | Описание |
|---|---|---|
| `GET` | `/` | Редирект на `/chat`. |
| `GET` | `/chat` | HTML-страница чата. |
| `GET` | `/chat/static/*` | Статические файлы (JS, CSS, изображения). |
| `GET` | `/chat/api/config` | JSON-конфигурация UI (размеры лимитов, фичи). |
| `POST` | `/chat/api/mcp/list-tools` | Получение списка инструментов от подключаемых MCP-серверов. Тело: `{"servers":[{"id":"...","name":"...","url":"...","enabled":true}]}`. |

---

## Сервис 2 — OpenAI-совместимый API

Позволяет использовать 1С:Напарник как OpenAI-совместимую модель. Подходит для IDE-плагинов, скриптов и других OpenAI-клиентов.

### Авторизация

Все запросы требуют ключ `OPENAI_COMPAT_API_KEY`:
- HTTP: заголовок `Authorization: Bearer <ключ>` или query-параметр `?api_key=<ключ>`.
- WebSocket: заголовок `Authorization` или query-параметр `?api_key=` при подключении.

### WebSocket — `ws://<host>/v1/chat/completions/ws`

Клиент шлёт стандартный OpenAI-запрос, сервер стримит ответ.

**Запрос клиента:**

```json
{
  "model": "1c-buddy",
  "stream": true,
  "messages": [
    {"role": "user", "content": "Напиши обработчик на BSL"}
  ]
}
```

**События сервера:**

| Тип | Поля | Описание |
|---|---|---|
| `chunk` | `data` | Объект OpenAI `chat.completion.chunk` (при `stream:true`). |
| `final` | `data` | Полный ответ `chat.completion` (при `stream:false`). |
| `done` | `data.conversation_id` | Конец потока. |
| `error` | `data.message` | Ошибка. |

### HTTP-эндпоинты

| Метод | Путь | Описание |
|---|---|---|
| `POST` | `/v1/models` | Список доступных моделей. |
| `POST` | `/v1/chat/completions` | Chat Completions. При `stream:true` — SSE (`text/event-stream`). |

---

## Сервис 3 — MCP-сервер

Model Context Protocol — стандарт для подключения LLM к инструментам. 1C Buddy предоставляет 8 встроенных инструментов для работы с 1С.

### Транспорты

| Транспорт | Эндпоинт | Назначение |
|---|---|---|
| **WebSocket** | `ws://<host>/mcp/ws` | JSON-RPC по сокету (рекомендуется). |
| **Streamable HTTP** | `POST /mcp` | JSON-RPC через HTTP (для совместимости). |
| **HTTP (инфо)** | `GET /mcp` | Информация о сервере. |
| **stdio** | `./1c-buddy mcp-stdio` | stdin/stdout (для IDE). |

### WebSocket — `ws://<host>/mcp/ws`

Стандартный MCP-транспорт: каждый кадр — одно JSON-RPC сообщение, ответы возвращаются кадрами в том же соединении.

Нотификации (без `id`) ответа не получают. Сессия привязывается к соединению автоматически (после `initialize` передавать `Mcp-Session-Id` не нужно).

**Пример сеанса:**

```jsonc
// Клиент → Сервер: инициализация
→ {"jsonrpc":"2.0","id":1,"method":"initialize",
   "params":{"protocolVersion":"2025-03-26","capabilities":{},
             "clientInfo":{"name":"my-client","version":"1"}}}

// Сервер → Клиент: результат
← {"jsonrpc":"2.0","id":1,
   "result":{"protocolVersion":"2025-03-26",
             "serverInfo":{"name":"1C.ai Gateway MCP","version":"1.4.1"},
             "capabilities":{"tools":{}}}}

// Клиент → Сервер: нотификация (без id)
→ {"jsonrpc":"2.0","method":"notifications/initialized"}

// Клиент → Сервер: список инструментов
→ {"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}

// Сервер → Клиент: 8 инструментов
← {"jsonrpc":"2.0","id":2,"result":{"tools":[...]}}

// Клиент → Сервер: вызов инструмента
→ {"jsonrpc":"2.0","id":3,"method":"tools/call",
   "params":{"name":"ask_1c_ai","arguments":{"question":"Как создать документ?"}}}

// Сервер → Клиент: результат
← {"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"..."}]}}
```

### Streamable HTTP — `POST /mcp`

JSON-RPC через HTTP. Сессия передаётся заголовком `Mcp-Session-Id` (возвращается при `initialize`). Нотификации получают `202 Accepted`.

```bash
# Инициализация
curl -s -X POST http://localhost:6002/mcp \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize",
       "params":{"protocolVersion":"2025-03-26","capabilities":{},
                 "clientInfo":{"name":"c","version":"1"}}}'

# Список инструментов (с заголовком сессии)
curl -s -X POST http://localhost:6002/mcp \
  -H "Content-Type: application/json" \
  -H "Mcp-Session-Id: <id>" \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}'
```

### Встроенные инструменты

| Инструмент | Описание |
|---|---|
| `ask_1c_ai` | Общий вопрос по платформе 1С. |
| `explain_1c_syntax` | Объяснение элемента синтаксиса 1С. |
| `check_1c_code` | Проверка BSL-кода (синтаксис / code review). |
| `modify_1c_code` | Изменение кода по инструкции. |
| `search_1c_documentation` | Поиск по документации платформы. |
| `search_its` | Поиск по базе знаний ИТС. |
| `fetch_its` | Получение документа ИТС по ID. |
| `diff_1c_documentation_versions` | Сравнение документации между версиями. |

---

## Режим MCP stdio

При запуске `./1c-buddy mcp-stdio` MCP-сервер работает через stdin/stdout (построчный JSON-RPC, без сети).

### Конфигурация для IDE

**Claude Desktop / Cursor (`claude_desktop_config.json`):**

```json
{
  "mcpServers": {
    "1c-buddy": {
      "command": "/path/to/1c-buddy",
      "args": ["mcp-stdio"],
      "env": {
        "ONEC_AI_TOKEN": "ваш_токен"
      }
    }
  }
}
```

**Zed (`settings.json`):**

```json
{
  "context": {
    "mcp": {
      "servers": {
        "1c-buddy": {
          "command": "/path/to/1c-buddy",
          "args": ["mcp-stdio"],
          "env": {
            "ONEC_AI_TOKEN": "ваш_токен"
          }
        }
      }
    }
  }
}
```

---

## Примеры

### Чат через WebSocket (Python)

```python
import asyncio, json, websockets

async def main():
    async with websockets.connect("ws://localhost:6002/chat/ws") as ws:
        await ws.send(json.dumps({
            "message": "Что такое HTTPЗапрос в 1С?",
            "conversation_id": "",
            "create_new_session": True,
        }))
        async for raw in ws:
            msg = json.loads(raw)
            if msg["type"] == "meta":
                print(f"Сессия: {msg['conversation_id']}")
            elif msg["type"] == "delta":
                print(msg["text"], end="", flush=True)
            elif msg["type"] == "tool_call":
                print(f"\n🔧 {msg['tool_name']}")
            elif msg["type"] == "done":
                print("\n✓")
                break
            elif msg["type"] == "error":
                print(f"\n✗ {msg['message']}")
                break

asyncio.run(main())
```

### Чат через WebSocket (Go)

```go
conn, _, _ := websocket.DefaultDialer.Dial("ws://localhost:6002/chat/ws", nil)
defer conn.Close()

conn.WriteJSON(map[string]any{
    "message":           "Что такое HTTPЗапрос в 1С?",
    "conversation_id":   "",
    "create_new_session": true,
})

for {
    _, data, _ := conn.ReadMessage()
    var msg map[string]any
    json.Unmarshal(data, &msg)
    switch msg["type"] {
    case "delta":
        fmt.Print(msg["text"])
    case "done":
        return
    case "error":
        fmt.Println(msg["message"])
        return
    }
}
```

### OpenAI-совместимый запрос (HTTP SSE)

```bash
curl -s http://localhost:6002/v1/chat/completions \
  -H "Authorization: Bearer $OPENAI_COMPAT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "1c-buddy",
    "stream": true,
    "messages": [{"role": "user", "content": "Объясни HTTPЗапрос в 1С"}]
  }'
```

### MCP по HTTP

```bash
curl -s -X POST http://localhost:6002/mcp \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
```

---

## Структура исходников

```
go/
├── main.go                        Точка входа, выбор режима (http / mcp-stdio).
├── internal/
│   ├── config/
│   │   └── config.go              Загрузка конфигурации из env + .env.
│   ├── onec/
│   │   ├── client.go              Клиент 1С:Напарник (сессии, SSE-стриминг, tool calls).
│   │   ├── models.go              Модели запросов/ответов 1С:Напарник API.
│   │   ├── helpers.go             TLS, cleanup, утилиты.
│   │   └── mcp_external.go        Вызов внешних MCP-серверов (HTTP).
│   ├── chat/
│   │   ├── server.go              Веб-чат: /chat, /chat/ws, /chat/api/*.
│   │   └── tools.go               Кастомные инструкции и MCP-конфигурация чата.
│   ├── openai/
│   │   ├── server.go              OpenAI API: /v1/models, /v1/chat/completions (SSE).
│   │   ├── ws.go                  OpenAI WebSocket: /v1/chat/completions/ws.
│   │   └── helpers.go             Утилиты (randHex, errorBody, writeJSON).
│   └── mcp/
│       ├── http.go                MCP Streamable HTTP транспорт.
│       ├── ws.go                  MCP WebSocket транспорт.
│       ├── stdio.go               MCP stdio транспорт.
│       ├── service.go             Исполнение 8 встроенных инструментов.
│       ├── catalog.go             Описания инструментов и JSON-схемы.
│       ├── upstream.go            Клиент для подключения к внешним MCP-серверам.
│       ├── session.go             Хранилище MCP-сессий.
│       ├── jsonrpc.go             Типы JSON-RPC 2.0.
│       ├── validation.go          Валидация аргументов инструментов.
│       └── helpers.go             ApiError, утилиты.
├── static/                        Фронтенд (скопирован из Python-проекта).
│   ├── index.html                 Страница чата.
│   ├── app.js                     Клиентский JS (WebSocket → UI).
│   ├── styles.css                 Стили.
│   └── ...                        Остальная статика.
├── go.mod / go.sum                Модуль и зависимости.
├── .gitignore                     Исключения из git.
└── README.md                      Этот файл.
```
