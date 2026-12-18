import {
  getMarketBalance,
  getMarketInventory,
  listMarketSkins,
  purchaseMarketSkin,
} from "./api/client";
import type { MarketSkin } from "./api/types";

export function initMarket(
  onBack: () => void,
  onError: (error: unknown) => void,
): void {
  const list = document.querySelector<HTMLDivElement>("#market-list");
  const balance = document.querySelector<HTMLElement>("#market-balance");
  const status = document.querySelector<HTMLParagraphElement>("#market-status");
  if (list === null || balance === null || status === null) {
    return;
  }

  document.querySelector<HTMLButtonElement>("#market-back")?.addEventListener("click", onBack);
  window.addEventListener("market:reload", () => {
    void loadMarket();
  });

  async function loadMarket(): Promise<void> {
    status.textContent = "Loading the shop...";
    list.replaceChildren();
    try {
      const [skins, wallet, inventory] = await Promise.all([
        listMarketSkins(),
        getMarketBalance(),
        getMarketInventory(),
      ]);
      balance.textContent = `${wallet.balance} credits`;
      renderSkins(skins, new Set(inventory.map((skin) => skin.id)));
      status.textContent = skins.length === 0 ? "No skins are available right now." : "";
    } catch (error) {
      status.textContent = "Could not load the shop. Please try again.";
      onError(error);
    }
  }

  function renderSkins(skins: MarketSkin[], ownedSkinIDs: Set<number>): void {
    list.replaceChildren();
    for (const skin of skins) {
      const card = document.createElement("article");
      card.className = "market-card";

      const preview = document.createElement("img");
      preview.className = "market-preview";
      preview.src = skin.background_image;
      preview.alt = `${skin.name} ship skin preview`;
      preview.loading = "lazy";

      const details = document.createElement("div");
      details.className = "market-details";
      const title = document.createElement("h2");
      title.textContent = skin.name;
      const price = document.createElement("p");
      price.className = "market-price";
      price.textContent = `${skin.price} credits`;

      const owned = ownedSkinIDs.has(skin.id);
      const buy = document.createElement("button");
      buy.type = "button";
      buy.className = "button button-primary";
      buy.textContent = owned ? "Owned" : "Buy";
      buy.disabled = owned;
      if (!owned) {
        buy.addEventListener("click", () => {
          void buySkin(skin.id, buy);
        });
      }

      details.append(title, price, buy);
      card.append(preview, details);
      list.append(card);
    }
  }

  async function buySkin(skinID: number, button: HTMLButtonElement): Promise<void> {
    button.disabled = true;
    button.textContent = "Purchasing...";
    try {
      await purchaseMarketSkin(skinID);
      await loadMarket();
    } catch (error) {
      button.disabled = false;
      button.textContent = "Buy";
      onError(error);
    }
  }
}
