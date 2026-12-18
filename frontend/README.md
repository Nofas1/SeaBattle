# SeaBattle frontend

The frontend is a TypeScript SPA without a UI framework. Build it with Node.js and the existing `esbuild` development dependency:

```powershell
cd frontend
npm install
node build.mjs
```

The bot cards are loaded at runtime from the authenticated `POST /bot` action `list_bots`; the frontend bundle contains no bot IDs.

## Run the game locally

1. Configure `DATABASE_URL`, `JWT_SECRET` (at least 32 bytes), and the selected AI provider key (`OPENROUTER_API_KEY` or `OPENAI_API_KEY`) in the appropriate environment files. Compose starts the PostgreSQL container for the bot services.
2. Start the proxy and bot services:

   ```powershell
   docker compose -f compose.yaml up --build -d
   ```

   For a local Go build, build services with `go build ./...` and run the proxy plus `simple_bot`, `smart_bot`, and `ai_bot` with their own working directories so each reads its config file.
3. Build the frontend bundle and start the Go frontend server from the repository root:

   ```powershell
   Set-Location frontend
   npm run build
   Set-Location ..
   go run ./frontend
   ```

4. Open <http://127.0.0.1:8080>, register or sign in, place all ten ships, then select an opponent and play. The proxy accepts browser requests from `http://127.0.0.1:8080` and `http://127.0.0.1:3000`.

The proxy listens on port `28080` by default. The frontend server proxies shop requests at `/market/` to `http://127.0.0.1:8085` by default; override this upstream with `SEABATTLE_MARKET_URL`. Python's static file server can serve the page, but cannot provide the chat WebSocket or shop proxy routes.

## Chat

The shared user chat is available to signed-in users on every screen. It connects through `/community-ws` to the dedicated chat service, which broadcasts messages to everyone in the shared room. Compose publishes this service on `http://127.0.0.1:8086`; override its frontend upstream with `SEABATTLE_CHAT_URL`.

The separate AI chat is available only during placement and battles against `ai_bot`. It connects through `/ws` to the AI bot at `http://127.0.0.1:8083` by default; override this upstream with `SEABATTLE_AI_CHAT_URL`. The AI bot uses the configured provider and model, with the selected provider's API key read only from `OPENROUTER_API_KEY` or `OPENAI_API_KEY` in its environment.

The shop is available from the opponent selection screen. It loads the skin catalog, wallet balance, and owned skins from the market service and submits purchases using the signed-in user's token.

## Game protocol

The proxy owns each game session in memory, tied to the authenticated user and an opaque `sessionId`. Sessions expire after two hours and are periodically collected. It validates the submitted fleet and every player shot, stores both fields and shot histories, detects sunk ships and the winner, and only returns the player's fleet, shot results, and game status. The opponent's field is never serialized to the browser.

`POST /bot` actions are `list_bots`, `start_game`, `shoot`, and `state`. A `shoot` request applies one player shot and, after a miss, one bot shot. If the bot hits and retains its turn, the frontend requests `state` again to advance the next bot shot until the turn returns to the player.
