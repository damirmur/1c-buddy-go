# 1C Buddy (Go)

Шлюз для платформы **1С:Напарник** (`https://code.1c.ai`), переписанный на Go. Заменяет
оригинальный Python/FastAPI-проект и переводит весь потоковый обмен на **WebSocket** (SSE
оставлено только для OpenAI-совместимого HTTP-API ради совместимости со стандартными
клиентами).

Один бинарник предоставляет сразу три интерфейса:

- **Веб-чат** (браузерный UI) — общение с 1С:Напарник через WebSocket.
- **OpenAI-совместимый API** — `/v1/chat/completions` (SSE) **и** его WebSocket-вариант.
- **MCP-сервер** (Model Context Protocol) — три транспорта: Streamable HTTP, **WebSocket**
  и stdio.

---

## Возможности

- Потоковая генерация ответов 1С:Напарник с промежуточными вызовами инструментов.
- WebSocket-стриминг для чата, MCP и OpenAI-совместимого API.
- 8 готовых MCP-инструментов (поиск по документации, ИТС, проверка/изменение BSL-кода,
  общие вопросы и т.д.).
- Поддержка кастомных инструкций и подключаемых MCP-серверов в чате (опционально).
- Маршрутизация тулколов 1С:Напарник на внешние MCP-серверы (`MCP_TOOL_CALL_MODE`).
- HTTP и stdio транспорты MCP для подключения из IDE (Claude Desktop, Zed, VS Code и др.).

---

## Требования и сборка

- Go 1.26+ (используется `gorilla/websocket`).
- Доступ к `https://code.1c.ai` и валидный токен (`ONEC_AI_TOKEN`).

```bash
cd go
go build -o 1c-buddy .        # собрать бинарь
go run . http --port 6002     # запустить HTTP-сервер
```

Зависимости загружаются через `go mod` (`github.com/gorilla/websocket`).

---

## Запуск

```bash
# HTTP-режим (чат + OpenAI API + MCP HTTP/WS)
./1c-buddy http [--host 0.0.0.0] [--port 6002]

# MCP поверх stdio (для подключения из IDE как локальный MCP-сервер)
./1c-buddy mcp-stdio          # алиас: stdio
```

> Порядок аргументов свободный: флаги `--host/--port/--log-level/--reload` можно указывать
> до или после имени режима (`http --port 6002` и `--port 6002 http` работают одинаково).

При отсутствии `OPENAI_COMPAT_API_KEY` OpenAI-совместимое API отключается (лог:
`OpenAI-compatible API disabled`).

---

## Конфигурация (переменные окружения)

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `ONEC_AI_TOKEN` | — | **Обязательно.** Токен 1С:Напарник. |
| `ONEC_AI_BASE_URL` | `https://code.1c.ai` | Базовый URL API. |
| `ONEC_AI_TIMEOUT` | `30` | Таймаут запросов к апстриму, сек. |
| `ONEC_AI_SKILL_NAME` | `custom` | Имя навыка. |
| `ONEC_AI_UI_LANGUAGE` | `russian` | Язык интерфейса/ответов. |
| `ONEC_AI_PROGRAMMING_LANGUAGE` | `""` | Язык программирования по умолчанию. |
| `ONEC_AI_SCRIPT_LANGUAGE` | `""` | Язык скриптов по умолчанию. |
| `DEFAULT_SSL_VERSION` | `""` | Версия БСП по умолчанию. |
| `DEFAULT_1C_CONFIGURATION` | `""` | Конфигурация 1С по умолчанию. |
| `MAX_ACTIVE_SESSIONS` | `300` | Макс. число активных сессий. |
| `SESSION_TTL` | `3600` | TTL сессии, сек. |
| `MCP_TOOL_INPUT_MIN_LENGTH` | `4` | Мин. длина аргумента инструмента. |
| `MCP_TOOL_INPUT_MAX_LENGTH` | `100000` | Макс. длина аргумента инструмента. |
| `MCP_TOOL_CALL_MODE` | `direct` | Режим вызова тулколов (`direct`/`mapping`/`auto`). |
| `ONEC_AI_INPUT_MAX_LENGTH` | `100000` | Глобальный лимит входа в апстрим. |
| `SSL_VERIFY` | `true` | Проверять TLS сертификаты апстрима. |
| `LOG_REQUEST_BODY_MAX_LENGTH` | `40000` | Макс. длина логируемого тела. |
| `MAX_ATTACHED_FILES_SIZE_KB` | `100` | Лимит вложений в чате, КБ. |
| `CHAT_CUSTOM_INSTRUCTIONS_ENABLED` | `false` | Разрешить кастомные инструкции в чате. |
| `CHAT_CUSTOM_INSTRUCTIONS_MAX_LENGTH` | `4000` | Лимит кастомных инструкций. |
| `CHAT_CUSTOM_MCP_ENABLED` | `false` | Разрешить подключаемые MCP в чате. |
| `CHAT_CUSTOM_MCP_MAX_SERVERS` | `10` | Макс. число подключаемых MCP-серверов. |
| `CHAT_CUSTOM_MCP_MAX_TOOLS_PER_SERVER` | `100` | Макс. инструментов на сервер. |
| `OPENAI_COMPAT_API_KEY` | `""` | Ключ OpenAI-совместимого API (вкл. при задании). |
| `PUBLIC_MODEL_ID` | `1c-buddy` | Идентификатор модели в `/v1/models`. |
| `HOST` | `0.0.0.0` | Адрес привязки HTTP. |
| `PORT` | `6002` | Порт HTTP. |
| `HTTPS_PROXY` / `NO_PROXY` | `""` | Настройки прокси исходящих запросов. |
| `SSL_CERT_FILE` / `SSL_CERT_DIR` | `""` | Кастомные CA-сертификаты. |

---

## HTTP-эндпоинты (для совместимости)

| Метод | Путь | Назначение |
|---|---|---|
| `GET` | `/` | Редирект на `/chat`. |
| `GET` | `/chat` | Веб-страница чата. |
| `GET` | `/chat/static/*` | Статика UI (`app.js`, `styles.css` и т.д.). |
| `GET` | `/chat/api/config` | JSON-конфигурация UI. |
| `GET` | `/chat/api/mcp/list-tools` | Список доступных MCP-инструментов (JSON). |
| `GET` | `/mcp` | Инфо MCP-сервера (`{"name","version","endpoint"}`). |
| `POST` | `/mcp` | MCP JSON-RPC (Streamable HTTP). |
| `POST` | `/v1/models` | Список моделей (OpenAI-совместимый). |
| `POST` | `/v1/chat/completions` | Чат-комплишн (SSE-стрим при `stream:true`). |

---

## WebSocket API

Все потоковые протоколы переведены на WebSocket. Сервер шлёт JSON-сообщения
вида `{"type": "<тип>", ...поля}`.

### 1. Чат — `ws://<host>/chat/ws`

Клиент **шлёт один** JSON-запрос (`StreamRequest`):

```json
{
  "message": "Как прочитать значение реквизита через объектный код?",
  "conversation_id": "",
  "create_new_session": false,
  "programming_language": "BSL",
  "parent_uuid": "",
  "workspace_instructions": "",
  "mcp_config": null,
  "active_mcp_mapping": null,
  "active_mcp_find_mapping": null
}
```

Сервер **стримит** события:

| `type` | Поля | Описание |
|---|---|---|
| `meta` | `conversation_id` | Идентификатор сессии (приходит первым). |
| `delta` | `text`, `message_id` | Инкрементальный кусок ответа (уже отрендеренный). |
| `reasoning` | `text` | Инкрементальный кусок рассуждения модели. |
| `tool_call` | `tool_call_id`, `tool_name`, `request_markdown` | Модель вызывает инструмент. |
| `tool_result` | `tool_call_id`, `tool_name`, `response_markdown`, `response_details`, `hide_after` | Результат инструмента. |
| `tool_followup` | `tool_call_id`, `text` | Уточняющий текст после инструмента. |
| `tokens` | `prompt_tokens`, `completion_tokens`, `total_tokens` | Статистика токенов. |
| `done` | — | Завершение потока. |
| `error` | `message` | Ошибка (например, `401` от апстрима). |

`delta` и `reasoning` всегда содержат **дописываемый** (инкрементальный) текст.

### 2. MCP — `ws://<host>/mcp/ws`

Стандартный транспорт MCP поверх WebSocket: каждый кадр — одно JSON-RPC сообщение,
ответы возвращаются кадрами в том же соединении. Нотификации (`"id"` отсутствует)
ответа не получают. Сессия привязывается к соединению (после `initialize` хранится
на стороне сервера, передавать `Mcp-Session-Id` не нужно).

Пример сеанса:

```jsonc
→ {"jsonrpc":"2.0","id":1,"method":"initialize",
   "params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"my-client","version":"1"}}}
← {"jsonrpc":"2.0","id":1,
   "result":{"protocolVersion":"2025-03-26",
             "serverInfo":{"name":"1C.ai Gateway MCP","version":"1.4.1"},
             "capabilities":{"tools":{}}}}
→ {"jsonrpc":"2.0","method":"notifications/initialized"}
→ {"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}
← {"jsonrpc":"2.0","id":2,"result":{"tools":[ /* 8 инструментов */ ]}}
→ {"jsonrpc":"2.0","id":3,"method":"tools/call",
   "params":{"name":"ask_1c_ai","arguments":{"question":"Как создать документ?"}}}
← {"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text","text":"..."}]}}
```

Доступные инструменты: `ask_1c_ai`, `explain_1c_syntax`, `check_1c_code`,
`modify_1c_code`, `search_1c_documentation`, `search_its`, `fetch_its`,
`diff_1c_documentation_versions`.

Дублирующий HTTP-транспорт — `POST /mcp` (сессия через заголовок `Mcp-Session-Id`,
нотификации → `202 Accepted`), инфо — `GET /mcp`.

### 3. OpenAI-совместимый чат — `ws://<host>/v1/chat/completions/ws`

Авторизация: заголовок `Authorization: Bearer <OPENAI_COMPAT_API_KEY>` **или** query-параметр
`?api_key=<OPENAI_COMPAT_API_KEY>`.

Клиент шлёт обычный OpenAI-запрос:

```json
{"model":"1c-buddy","stream":true,
 "messages":[{"role":"user","content":"Напиши обработчик на BSL"}]}
```

Сервер стримит сообщения-конверты:

| `type` | Поля | Описание |
|---|---|---|
| `chunk` | `data` | Объект OpenAI `chat.completion.chunk` (как в SSE). |
| `final` | `data` | Полный ответ `chat.completion` (при `stream:false`). |
| `done` | `data.conversation_id` | Конец потока. |
| `error` | `data.message` | Ошибка апстрима/валидации. |

Дублирующий HTTP-эндпоинт — `POST /v1/chat/completions` (SSE при `stream:true`) и
`POST /v1/models`.

---

## Режим MCP stdio

При запуске `./1c-buddy mcp-stdio` MCP-сервер работает поверх stdin/stdout
(построчный JSON-RPC, без сети) — для подключения как локальный MCP-сервер из IDE.

Пример конфигурации Claude Desktop / Zed:

```json
{
  "mcpServers": {
    "1c-buddy": {
      "command": "/abs/path/to/1c-buddy",
      "args": ["mcp-stdio"],
      "env": { "ONEC_AI_TOKEN": "<токен>" }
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
        await ws.send(json.dumps({"message": "Привет"}))
        async for raw in ws:
            msg = json.loads(raw)
            if msg["type"] == "delta":
                print(msg["text"], end="", flush=True)
            elif msg["type"] in ("done", "error"):
                break

asyncio.run(main())
```

### OpenAI-совместимый запрос (curl, HTTP SSE)

```bash
curl -s http://localhost:6002/v1/chat/completions \
  -H "Authorization: Bearer $OPENAI_COMPAT_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"1c-buddy","stream":true,
       "messages":[{"role":"user","content":"Объясни HTTPЗапрос в 1С"}]}'
```

### MCP по HTTP (curl)

```bash
curl -s -X POST http://localhost:6002/mcp \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize",
       "params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}'
```

---

## Структура исходников (`go/`)

```
main.go                  Точка входа, выбор режима (http / mcp-stdio).
internal/config         Загрузка конфигурации из env.
internal/onec           Клиент 1С:Напарник: сессии, SSE→поток, вызовы инструментов, внешние MCP.
internal/chat           Веб-чат: UI, /chat/ws, /chat/api/*.
internal/openai         OpenAI-совместимый API (HTTP SSE + WebSocket).
internal/mcp            MCP-сервер: HTTP, WebSocket и stdio транспорты, 8 инструментов.
static/                 Скопированный фронтенд (app.js использует WebSocket).
```
