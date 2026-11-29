import { state } from "./state";

interface ChatEnvelope {
  name: string;
  text: string;
}

interface ChatWidgetOptions {
  toggleId: string;
  panelId: string;
  closeId: string;
  reconnectId: string;
  messagesId: string;
  statusId: string;
  formId: string;
  inputId: string;
  sendId: string;
  endpoint: string;
  kind: "community" | "ai";
}

interface ChatWidget {
  close: () => void;
  setAvailable: (available: boolean) => void;
}

function createChatWidget(options: ChatWidgetOptions, onOpen: () => void): ChatWidget {
  const toggle = document.querySelector<HTMLButtonElement>(`#${options.toggleId}`);
  const panel = document.querySelector<HTMLElement>(`#${options.panelId}`);
  const closeButton = document.querySelector<HTMLButtonElement>(`#${options.closeId}`);
  const reconnectButton = document.querySelector<HTMLButtonElement>(`#${options.reconnectId}`);
  const messages = document.querySelector<HTMLDivElement>(`#${options.messagesId}`);
  const status = document.querySelector<HTMLParagraphElement>(`#${options.statusId}`);
  const form = document.querySelector<HTMLFormElement>(`#${options.formId}`);
  const input = document.querySelector<HTMLInputElement>(`#${options.inputId}`);
  const sendButton = document.querySelector<HTMLButtonElement>(`#${options.sendId}`);

  if (toggle === null || panel === null || closeButton === null || reconnectButton === null ||
      messages === null || status === null || form === null || input === null || sendButton === null) {
    throw new Error(`Chat interface "${options.panelId}" is incomplete`);
  }

  let socket: WebSocket | null = null;
  let available = false;

  function setStatus(message: string, canReconnect: boolean): void {
    status.textContent = message;
    reconnectButton.classList.toggle("hidden", !canReconnect);
    sendButton.disabled = socket?.readyState !== WebSocket.OPEN;
  }

  function addMessage(text: string, role: "user" | "other" | "system", sender?: string): void {
    const message = document.createElement("div");
    message.className = `chat-message ${role}`;
    if (sender !== undefined && sender.length > 0) {
      const author = document.createElement("span");
      author.className = "chat-message-author";
      author.textContent = sender;
      message.appendChild(author);
    }
    const body = document.createElement("span");
    body.className = "chat-message-text";
    body.textContent = text;
    message.appendChild(body);
    messages.appendChild(message);
    messages.scrollTop = messages.scrollHeight;
  }

  function displayIncomingMessage(data: string): void {
    if (options.kind === "ai") {
      addMessage(data, "other", "AI");
      return;
    }

    let envelope: Partial<ChatEnvelope>;
    try {
      envelope = JSON.parse(data) as Partial<ChatEnvelope>;
    } catch {
      setStatus("The chat server sent an unsupported response.", false);
      return;
    }
    if (typeof envelope.name !== "string" || typeof envelope.text !== "string") {
      setStatus("The chat server sent an unsupported response.", false);
      return;
    }

    addMessage(envelope.text, envelope.name === state.username ? "user" : "other", envelope.name);
  }

  function connect(): void {
    if (socket?.readyState === WebSocket.CONNECTING || socket?.readyState === WebSocket.OPEN) {
      return;
    }

    setStatus("Connecting...", false);
    const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
    const query = options.kind === "community"
      ? `?name=${encodeURIComponent(state.username || "anon")}`
      : "";
    try {
      socket = new WebSocket(`${protocol}//${window.location.host}${options.endpoint}${query}`);
    } catch {
      setStatus("Unable to connect to the chat server.", true);
      return;
    }

    const currentSocket = socket;
    currentSocket.addEventListener("open", () => {
      if (socket !== currentSocket) {
        return;
      }
      setStatus("Connected", false);
    });
    currentSocket.addEventListener("message", (event: MessageEvent<unknown>) => {
      if (socket !== currentSocket) {
        return;
      }
      if (typeof event.data !== "string") {
        setStatus("The chat server sent an unsupported response.", false);
        return;
      }
      displayIncomingMessage(event.data);
    });
    currentSocket.addEventListener("error", () => {
      if (socket === currentSocket) {
        setStatus("Chat connection error. Waiting for disconnect...", false);
      }
    });
    currentSocket.addEventListener("close", () => {
      if (socket !== currentSocket) {
        return;
      }
      setStatus("Connection to server closed.", true);
      addMessage("Connection to server closed.", "system");
    });
  }

  function setPanelOpen(open: boolean): void {
    if (open && !available) {
      return;
    }
    panel.classList.toggle("hidden", !open);
    toggle.setAttribute("aria-expanded", String(open));
    toggle.setAttribute("aria-label", open ? "Close chat" : "Open chat");
    if (open) {
      onOpen();
      connect();
      input.focus();
    }
  }

  function setAvailable(nextAvailable: boolean): void {
    available = nextAvailable;
    toggle.classList.toggle("hidden", !available);
    if (!available) {
      setPanelOpen(false);
      socket?.close();
      socket = null;
      setStatus("Disconnected", false);
    }
  }

  toggle.addEventListener("click", () => setPanelOpen(panel.classList.contains("hidden")));
  closeButton.addEventListener("click", () => setPanelOpen(false));
  reconnectButton.addEventListener("click", connect);
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const message = input.value.trim();
    const activeSocket = socket;
    if (message.length === 0 || activeSocket?.readyState !== WebSocket.OPEN) {
      return;
    }

    try {
      activeSocket.send(message);
    } catch {
      setStatus("Unable to send the message. Try reconnecting.", true);
      return;
    }
    input.value = "";
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !panel.classList.contains("hidden")) {
      setPanelOpen(false);
      toggle.focus();
    }
  });

  return { close: () => setPanelOpen(false), setAvailable };
}

export function initChat(): (communityAvailable: boolean, aiAvailable: boolean) => void {
  let closeAIChat = (): void => {};
  const communityChat = createChatWidget({
    toggleId: "chat-toggle",
    panelId: "chat-panel",
    closeId: "chat-close",
    reconnectId: "chat-reconnect",
    messagesId: "chat-messages",
    statusId: "chat-status",
    formId: "chat-form",
    inputId: "chat-input",
    sendId: "chat-send",
    endpoint: "/community-ws",
    kind: "community",
  }, () => closeAIChat());

  const aiChat = createChatWidget({
    toggleId: "ai-chat-toggle",
    panelId: "ai-chat-panel",
    closeId: "ai-chat-close",
    reconnectId: "ai-chat-reconnect",
    messagesId: "ai-chat-messages",
    statusId: "ai-chat-status",
    formId: "ai-chat-form",
    inputId: "ai-chat-input",
    sendId: "ai-chat-send",
    endpoint: "/ws",
    kind: "ai",
  }, () => communityChat.close());
  closeAIChat = aiChat.close;

  return (communityAvailable, aiAvailable) => {
    communityChat.setAvailable(communityAvailable);
    aiChat.setAvailable(aiAvailable);
  };
}
