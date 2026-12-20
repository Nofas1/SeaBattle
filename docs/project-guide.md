# SeaBattle: карта проекта

Этот документ — ориентир по текущей реализации: из чего состоит приложение,
какие сервисы за что отвечают и куда идти, когда нужно менять конкретное
поведение. Это описание существующего кода, а не целевая архитектура.

Практические шаблоны для новых изменений вынесены в
[patterns-and-examples.md](./patterns-and-examples.md). Настройка Google OAuth
описана отдельно в [oauth.md](./oauth.md).

## 1. Что это за проект

SeaBattle — веб-приложение «Морской бой» с Go-бэкендом и TypeScript SPA.
Запуск в Compose поднимает набор отдельных сервисов:

```text
Браузер
  └─ frontend (статические файлы + reverse proxy)
       ├─ proxy ── PostgreSQL
       │    ├─ simple_bot
       │    ├─ smart_bot ── PostgreSQL
       │    └─ ai_bot ── LLM-провайдер
       ├─ chat (общая комната WebSocket)
       └─ market ── PostgreSQL
```

`frontend` обслуживает страницу и проксирует запросы браузера к API, чату и
магазину. `proxy` отвечает за вход, OAuth и авторитетное состояние матча.
Боты — самостоятельные HTTP-сервисы, а магазин и чаты отделены от игровой
логики.

Основные технологии: Go 1.25, стандартный `net/http`, PostgreSQL, JWT,
WebSocket (`gorilla/websocket`), TypeScript без UI-фреймворка и `esbuild`.
Сервис AI использует OpenAI-совместимый API через `openai-go`.

## 2. Где искать нужный код

| Если нужно изменить… | Начни здесь |
|---|---|
| Игровые правила, валидность флота, ходы, победу | [`proxy/cmd/game.go`](../proxy/cmd/game.go) |
| Игровой HTTP API, логин, CORS, маршруты и проксирование | [`proxy/cmd/main.go`](../proxy/cmd/main.go) |
| Пароли, JWT и проверку токена | [`proxy/middleware/auth.go`](../proxy/middleware/auth.go) |
| Google OAuth | [`proxy/cmd/google_oauth.go`](../proxy/cmd/google_oauth.go), [`proxy/internal/oauth/google.go`](../proxy/internal/oauth/google.go), [`oauth.md`](./oauth.md) |
| SQL-операции proxy и историю матчей | [`proxy/repository/repository.go`](../proxy/repository/repository.go) |
| Поведение простого бота | [`simple_bot/internal/simple_bot.go`](../simple_bot/internal/simple_bot.go) |
| Поведение и сохранённую память smart bot | [`smart_bot/internal/smart_bot.go`](../smart_bot/internal/smart_bot.go), [`smart_bot/internal/repository/repository.go`](../smart_bot/internal/repository/repository.go) |
| Запросы к LLM и промпты AI-бота | [`ai_bot/internal/ai_bot.go`](../ai_bot/internal/ai_bot.go), [`ai_bot/internal/adapters/openai/adapter.go`](../ai_bot/internal/adapters/openai/adapter.go) |
| Контракт LLM-клиента | [`ai_bot/internal/ports/model.go`](../ai_bot/internal/ports/model.go) |
| API и правила магазина | [`market/api/handler.go`](../market/api/handler.go), [`market/internal/app.go`](../market/internal/app.go) |
| Покупки, баланс и SQL магазина | [`market/internal/repository/repository.go`](../market/internal/repository/repository.go) |
| Авторизацию администратора/пользователя магазина | [`market/internal/auth/admin.go`](../market/internal/auth/admin.go) |
| Общий чат | [`chat/main.go`](../chat/main.go) |
| Экран, переходы и запуск фронтенда | [`frontend/src/app.ts`](../frontend/src/app.ts) |
| Состояние игры в браузере | [`frontend/src/state.ts`](../frontend/src/state.ts) |
| HTTP-клиент, токен, запросы и типы API | [`frontend/src/api/client.ts`](../frontend/src/api/client.ts), [`frontend/src/api/types.ts`](../frontend/src/api/types.ts) |
| Расстановку кораблей и отображение поля | [`frontend/src/placement.ts`](../frontend/src/placement.ts), [`frontend/src/render.ts`](../frontend/src/render.ts) |
| Ходы и отрисовку боя | [`frontend/src/battle.ts`](../frontend/src/battle.ts) |
| Список ботов, магазин, чат, авторизацию UI | [`frontend/src/bots.ts`](../frontend/src/bots.ts), [`frontend/src/market.ts`](../frontend/src/market.ts), [`frontend/src/chat.ts`](../frontend/src/chat.ts), [`frontend/src/auth.ts`](../frontend/src/auth.ts) |

Общие игровые типы и коды клеток находятся в
[`my_types/types.go`](../my_types/types.go). Конфигурация Compose — в
[`compose.yaml`](../compose.yaml).

## 3. Ответственность сервисов

### Frontend

[`frontend/`](../frontend) — SPA на TypeScript без React/Vue и без отдельного
bundler-конфига: `build.mjs` вызывает esbuild, который собирает
`src/app.ts` в `dist/bundle.js`. HTML и CSS лежат рядом.

- `app.ts` запускает приложение, восстанавливает сессию, переключает экраны,
  связывает модули событий.
- `state.ts` хранит общее состояние SPA: пользователя, экран, выбранного бота,
  поле, корабли и состояние матча.
- `api/client.ts` — единое место для `fetch`, bearer-токена, таймаута,
  обработки HTTP-ошибок и игровых/магазинных запросов.
- `api/types.ts` — TypeScript-контракт с API. Изменения серверного JSON обычно
  нужно отразить здесь.
- `auth.ts`, `bots.ts`, `placement.ts`, `battle.ts`, `market.ts`, `chat.ts`
  реализуют изолированные части UI; `render.ts` рисует клетки доски.
- `server.go` встраивает статические файлы в Go-бинарник и проксирует пути
  API, WebSocket и магазина. Для работы чатов нужен именно этот сервер, а не
  простой static file server.

Клиент хранит JWT в `localStorage` под ключом `sb_token`. Для обычного локального
запуска порт `8080` направляет API на `28080`; магазин, общий чат и AI-чат
проходят через прокси фронтенд-сервера.

### Proxy

[`proxy/`](../proxy) — центральный API и координатор матча.

- `cmd/main.go`: входные маршруты, reverse proxy, CORS, JWT middleware,
  Google OAuth и запуск HTTP.
- `cmd/game.go`: `POST /bot`, управление игровыми сессиями, генерация поля,
  проверка флота и выстрелов, вызовы ботов и сериализация безопасного ответа.
- `middleware/auth.go`: регистрация, bcrypt-хеш пароля, JWT выпуск/проверка.
- `cmd/google_oauth.go` и `internal/oauth/`: OAuth flow и настройки/валидация.
- `repository/repository.go`: PostgreSQL-операции пользователей, OAuth-связи
  и результатов матчей.
- `config.yaml`: адрес proxy и URL ботов; секреты читаются из окружения.

Состояние матча хранится в памяти процесса proxy. Идентификатор сессии
случайный, привязан к пользователю, продлевается при ходе и истекает через
два часа неактивности. Сборщик удаляет просроченные записи; перезапуск proxy
не сохраняет активные матчи.

Proxy является авторитетным для обоих полей. Клиент отправляет только своё
поле при создании матча и координаты выстрела; сервер не отправляет браузеру
поле противника. Сервер сам определяет попадания, потопления и победителя.

### Боты

Каждый бот слушает собственный HTTP API. Proxy выбирает сервис из
конфигурационного `bots` и вызывает его по внутреннему URL.

| Сервис | Поведение | Состояние между ходами |
|---|---|---|
| `simple_bot` | Случайная свободная клетка для выстрела; случайные координаты/направление для размещения | Нет |
| `smart_bot` | После попадания переключается на поиск соседних клеток; хранит цель/память и состояние по `user_key` | PostgreSQL |
| `ai_bot` | Выстрел, расстановка и текстовый чат через выбранный LLM | Основная игровая эвристика у LLM; формат ответа проверяется локально |

Общие для ботов HTTP-маршруты: `/health`, `/shoot`, `/set_result`, `/place`.
У `smart_bot` также есть `/start` и `/game_over`; у `ai_bot` — `/ws` для
AI-чата. Протоколы немного различаются: `smart_bot` использует `user_key`
для состояния игры; AI размещает весь флот последовательными запросами
`/place`; simple bot не имеет игровой сессии.

Интерфейсы ботов внедряются в HTTP Handler, что позволяет тестировать
обработчики со стабами без запуска реального сервиса.

### Market

[`market/`](../market) — отдельный HTTP-сервис магазина корабельных скинов.
`api/handler.go` разбирает запросы и переводит доменные ошибки в HTTP-коды;
`internal/app.go` описывает сущности/ошибки/интерфейс репозитория;
`internal/repository/` содержит PostgreSQL-реализацию, включая атомарную
покупку в транзакции.

- Публичный каталог показывает только доступные для покупки скины.
- Пользовательские маршруты требуют JWT и разрешают операции для текущего
  аккаунта: баланс, инвентарь, история и покупка.
- Административные маршруты управляют каталогом и защищены allowlist
  `MARKET_ADMIN_USERS`.
- Удаление скина по API выключает продажи, сохраняя запись и историю.
- Покупка проверяет наличие/доступность скина, баланс и повторное владение;
  списание, запись инвентаря и истории выполняются одной транзакцией.

Маршруты магазина регистрируются в `market/api/handler.go`; фронтенд-сервер
проксирует пользовательские GET и POST маршруты `/market/...`. Админские
маршруты напрямую в браузерный proxy фронтенда сейчас не включены.

### Chat

[`chat/main.go`](../chat/main.go) — отдельная общая WebSocket-комната.
Каждый клиент получает read-loop и write-loop; `Hub` владеет реестром
клиентов и обрабатывает регистрацию, отключение и broadcast через каналы.
Имя приходит query-параметром `name` (если отсутствует — `anon`).

AI-чат — другой канал: WebSocket `/ws` на `ai_bot`, доступный на экранах
расстановки/боя против AI-бота. Не смешивай его с общей комнатой.

## 4. Игровая модель и протокол

Поле — матрица 10×10, индексируется как `field[x][y]` (первая размерность —
координата `x`). Флот неизменённого размера:

```text
4, 3, 3, 2, 2, 2, 1, 1, 1, 1
```

Корабли должны быть прямыми и не касаться друг друга, в том числе по
диагонали. Proxy проверяет размерность матрицы, значения клеток, связность и
прямолинейность каждого корабля, отсутствие касаний и точный состав флота.
Проверка — в `validatePlayerField` в
[`proxy/cmd/game.go`](../proxy/cmd/game.go).

Коды в [`my_types/types.go`](../my_types/types.go):

| Значение | Константа | Значение в ходе |
|---:|---|---|
| 0 | `EMPTY` | Вода / нестреляная клетка |
| 1 | `SHIP` | Неповреждённая часть корабля |
| 2 | `SHOOTED` | Попадание |
| 3 | `MISSED` | Промах |
| 4 | `FILL` | Вспомогательное значение |

Результат выстрела: `Miss`, `Hit`, `Sink`, `Already`. В игре повторный выстрел
от игрока отклоняется; `Already` используется в сообщении боту, если сам бот
повторил уже выбранную клетку.

### `POST /bot`

Запросы требуют `Authorization: Bearer <JWT>`. Владелец сессии определяется
из токена, не из тела запроса.

| `action` | Доп. поля | Результат |
|---|---|---|
| `list_bots` | — | `{ "bots": ["ai_bot", "simple_bot", "smart_bot"] }`, отсортированный список конфигурации |
| `start_game` | `playerField`; `?bot=<botId>` в URL | `201`, начальное состояние и `sessionId` |
| `shoot` | `sessionId`, `x`, `y` | `200`, обновлённое состояние, выстрел игрока и, если ход перешёл боту, выстрел бота |
| `state` | `sessionId` | `200`, актуальное состояние; если сейчас ход бота, сервер делает его ход |

Упрощённое поле ответа: `sessionId`, `playerShot`, `botShot`, `yourTurn`,
`gameOver`, `winner`, `playerField.ships`, `enemyShotsOnPlayerField`,
`playerShotsOnEnemyField`. Только своё поле игрока сериализуется целиком;
состояние противника представлено историей выстрелов и результатами.

Промах передаёт ход боту. Попадание сохраняет ход у стрелявшего. Поэтому
frontend после `shoot` продолжает запрашивать `state`, пока сервер сообщает
ход бота. Истина о ходе всегда на сервере.

### API остальных сервисов

- Proxy auth: `POST /register`, `POST /login`, `GET /verify`; Google OAuth —
  `GET /auth/google` и `GET /auth/google/callback`.
- Боты: `GET /health`; игровые POST endpoint-ы перечислены в разделе «Боты».
- Market: `GET /healthz`, `GET /skins`, пользовательские
  `/me/balance`, `/me/inventory`, `/me/purchases`,
  `/me/skins/{id}/purchase`; админские `/admin/skins` и операции с ценой и
  доступностью. Метод/ответы смотри в
  [`market/api/handler.go`](../market/api/handler.go).
- Общий чат: WebSocket `/community-ws`.
- AI-чат: WebSocket `/ws`.

## 5. Хранение данных и миграции

PostgreSQL объявлен в `compose.yaml`; proxy, smart bot и market используют
`DATABASE_URL`. Миграции каждого компонента лежат рядом с его `db/migrate.go`
и каталогом `db/migrations/`, с парами `.up.sql` / `.down.sql`.

| Миграции | Назначение по текущим файлам |
|---|---|
| `proxy/db/migrations` | `users`, `sb_history`, `matches`, связь Google OAuth |
| `smart_bot/db/migrations` | состояния и память умного бота, индексы и совместимость версий |
| `market/db/migrations` | каталог скинов, кошельки, история покупок, инвентарь |
| `simple_bot/db/migrations`, `ai_bot/db/migrations` | оставшиеся SQL-миграции users/history/matches; текущая логика этих ботов не подключает repository и не использует эти таблицы |

Схема миграций smart bot имеет собственный tracking table, чтобы версии
миграций не конфликтовали с proxy, хотя база может быть общей. Перед изменением
схемы проверь `Migrate()` конкретного сервиса и существующие `.up/.down.sql`;
не переноси миграцию в другой сервис автоматически.

Активная игровая сессия — исключение: она живёт в памяти proxy, а не в SQL.
См. также OAuth-особенности и требуемые настройки в
[`oauth.md`](./oauth.md).

## 6. Конфигурация и локальный запуск

### Основные параметры

Секреты не должны попадать в код или документацию с реальными значениями.
Используй `.env.example` как список переменных, а настоящие значения задавай
локально/через secret mount.

- Корневой `.env`: `DATABASE_URL`, пароль Postgres, `JWT_SECRET` (не короче
  32 байт), `MARKET_ADMIN_USERS` и параметры Google OAuth.
- `proxy/config.yaml`: bind-адрес, порт и URL ботов. OAuth и адреса auth/chat
  также настраиваются окружением.
- `ai_bot/config.yaml` и `ai_bot/.env`: провайдер/модель и ключ
  `OPENROUTER_API_KEY` либо `OPENAI_API_KEY`.
- Frontend server: `FRONTEND_URL`, `SEABATTLE_API_URL`,
  `SEABATTLE_MARKET_URL`, `SEABATTLE_CHAT_URL`, `SEABATTLE_AI_CHAT_URL`.
- Compose публикует frontend `8080`, proxy `28080`, simple bot `8081`,
  smart bot `8082`, AI bot `8083`, market `8085`, chat `8086`.

Google OAuth требует зарегистрировать точный redirect URI. Подробные
предусловия, cookie и локальный сценарий — в [`oauth.md`](./oauth.md).

### Запуск через Docker Compose

Из корня репозитория (PowerShell):

```powershell
docker compose -f compose.yaml up --build
```

Для первого запуска заполнить локальный `.env` на основе `.env.example`,
установить соответствующий пароль базы и JWT secret, подготовить OAuth
credentials и ключ AI-провайдера. Значения не коммитить.

### Локальная сборка фронтенда

```powershell
Set-Location frontend
npm install
npm run build
Set-Location ..
go run ./frontend
```

Локальные Go-сервисы запускаются отдельно; боты читают собственные
`config.yaml`, proxy — `proxy/config.yaml`. Адреса и доступность PostgreSQL
должны соответствовать выбранному способу запуска.

## 7. Проверки

Минимальные общие команды из корня:

```powershell
go test ./...
```

Для изменений фронтенда:

```powershell
Set-Location frontend
npm run build
```

Проверки HTTP обработчиков обычно написаны через `net/http/httptest`;
сложные зависимости заменяются интерфейсами/стабами. После изменения JSON
контракта проверь обе стороны: Go encoder/decoder и
`frontend/src/api/types.ts` вместе с функциями в `api/client.ts`.

## 8. Быстрый маршрут изменения

1. Найди владельца поведения по таблице «Где искать нужный код».
2. Установи границу контракта: API, JSON поля, SQL или внутренний интерфейс.
3. Проверь все потребители контракта (proxy ↔ bot, backend ↔ frontend,
   handler ↔ repository).
4. Реализуй изменение по слоям и обработай ошибки явно.
5. Добавь/обнови сфокусированный тест в существующем стиле.
6. Запусти минимальную проверку из раздела выше.
7. Если менялась БД, добавь up/down миграции и проверь именно тот migrator,
   который их применяет.
