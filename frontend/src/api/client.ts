import type {
  AuthRequest,
  AuthResponse,
  BotListResponse,
  BotShootRequest,
  BotShootResponse,
  GameStateRequest,
  MarketBalanceResponse,
  MarketSkin,
  PlayerField,
  StartGameRequest,
  StartGameResponse,
  VerifyResponse,
} from "./types";

export let baseURL = "";
const marketBaseURL = "";
let jwtToken: string | null = null;
const DEFAULT_REQUEST_TIMEOUT_MS = 35000;

export class ApiError extends Error {
  constructor(message: string, public readonly status: number) {
    super(message);
    this.name = "ApiError";
  }
}

export function setBaseURL(url: string): void {
  baseURL = url.replace(/\/+$/, "");
}

export function setToken(token: string): void {
  jwtToken = token;
}

export function clearToken(): void {
  jwtToken = null;
}

async function request<T>(
  path: string,
  method: "GET" | "POST",
  body?: unknown,
  authenticated = false,
  timeoutMs = DEFAULT_REQUEST_TIMEOUT_MS,
  requestBaseURL = baseURL,
): Promise<T> {
  const headers = new Headers();
  if (body !== undefined) {
    headers.set("Content-Type", "application/json");
  }
  if (authenticated && jwtToken !== null) {
    headers.set("Authorization", `Bearer ${jwtToken}`);
  }

  const controller = new AbortController();
  const timeout = timeoutMs > 0
    ? window.setTimeout(() => controller.abort(), timeoutMs)
    : undefined;
  let response: Response;
  try {
    response = await fetch(`${requestBaseURL}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: controller.signal,
    });
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") {
      throw new ApiError("Cannot reach server: request timed out.", 0);
    }
    throw new ApiError("Cannot reach server.", 0);
  } finally {
    if (timeout !== undefined) {
      window.clearTimeout(timeout);
    }
  }

  const raw = await response.text();
  if (!response.ok) {
    throw new ApiError(raw.trim() || `Request failed with HTTP ${response.status}.`, response.status);
  }
  if (raw.length === 0) {
    return undefined as T;
  }
  try {
    return JSON.parse(raw) as T;
  } catch {
    throw new ApiError("Server returned invalid JSON.", response.status);
  }
}

export function login(name: string, password: string): Promise<AuthResponse> {
  const body: AuthRequest = { name, password };
  return request<AuthResponse>("/login", "POST", body);
}

export function register(name: string, password: string): Promise<void> {
  const body: AuthRequest = { name, password };
  return request<void>("/register", "POST", body);
}

export function verify(): Promise<VerifyResponse> {
  return request<VerifyResponse>("/verify", "GET", undefined, true);
}

export function listBots(): Promise<BotListResponse> {
  return request<BotListResponse>("/bot", "POST", { action: "list_bots" }, true);
}

export function startGame(botId: string, playerField: PlayerField): Promise<StartGameResponse> {
  const body: StartGameRequest = { action: "start_game", playerField };
  const query = new URLSearchParams({ bot: botId }).toString();
  const timeoutMs = botId === "ai_bot" ? 0 : DEFAULT_REQUEST_TIMEOUT_MS;
  return request<StartGameResponse>(`/bot?${query}`, "POST", body, true, timeoutMs);
}

export function shoot(sessionId: string, x: number, y: number): Promise<BotShootResponse> {
  const body: BotShootRequest = { action: "shoot", sessionId, x, y };
  return request<BotShootResponse>("/bot", "POST", body, true);
}

export function getGameState(sessionId: string): Promise<BotShootResponse> {
  const body: GameStateRequest = { action: "state", sessionId };
  return request<BotShootResponse>("/bot", "POST", body, true);
}

export function listMarketSkins(): Promise<MarketSkin[]> {
  return request<MarketSkin[]>("/market/skins", "GET", undefined, false, DEFAULT_REQUEST_TIMEOUT_MS, marketBaseURL);
}

export function getMarketBalance(): Promise<MarketBalanceResponse> {
  return request<MarketBalanceResponse>(
    "/market/me/balance", "GET", undefined, true, DEFAULT_REQUEST_TIMEOUT_MS, marketBaseURL,
  );
}

export function getMarketInventory(): Promise<MarketSkin[]> {
  return request<MarketSkin[]>(
    "/market/me/inventory", "GET", undefined, true, DEFAULT_REQUEST_TIMEOUT_MS, marketBaseURL,
  );
}

export function purchaseMarketSkin(skinId: number): Promise<void> {
  return request<void>(
    `/market/me/skins/${skinId}/purchase`,
    "POST",
    undefined,
    true,
    DEFAULT_REQUEST_TIMEOUT_MS,
    marketBaseURL,
  );
}
