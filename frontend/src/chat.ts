export function initChat(): (available: boolean) => void {
  const toggle = document.querySelector<HTMLButtonElement>("#chat-toggle");
  const panel = document.querySelector<HTMLElement>("#chat-panel");
  const closeButton = document.querySelector<HTMLButtonElement>("#chat-close");
  const reconnectButton = document.querySelector<HTMLButtonElement>("#chat-reconnect");
  const messages = document.querySelector<HTMLDivElement>("#chat-messages");
  const status = document.querySelector<HTMLParagraphElement>("#chat-status");
  const form = document.querySelector<HTMLFormElement>("#chat-form");
  const input = document.querySelector<HTMLInputElement>("#chat-input");
  const sendButton = document.querySelector<HTMLButtonElement>("#chat-send");

  if (toggle === null || panel === null || closeButton === null || reconnectButton === null ||
      messages === null || status === null || form === null || input === null || sendButton === null) {
    throw new Error("Chat interface is incomplete");
  }

  let socket: WebSocket | null = null;
  let available = false;

  function setStatus(message: string, canReconnect: boolean): void {
    status.textContent = message;
    reconnectButton.classList.toggle("hidden", !canReconnect);
    sendButton.disabled = socket?.readyState !== WebSocket.OPEN;
  }

  function addMessage(text: string, role: "user" | "ai"): void {
    const message = document.createElement("div");
    message.className = `chat-message ${role}`;
    message.textContent = text;
    messages.appendChild(message);
    messages.scrollTop = messages.scrollHeight;
  }

  function connect(): void {
    if (socket?.readyState === WebSocket.CONNECTING || socket?.readyState === WebSocket.OPEN) {
      return;
    }

    setStatus("Connecting...", false);
    const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
    try {
      socket = new WebSocket(`${protocol}//${window.location.host}/ws`);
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
      addMessage(event.data, "ai");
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
      addMessage("Connection to server closed.", "ai");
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
    addMessage(message, "user");
    input.value = "";
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !panel.classList.contains("hidden")) {
      setPanelOpen(false);
      toggle.focus();
    }
  });

  return setAvailable;
}
