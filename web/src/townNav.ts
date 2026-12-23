// 城鎮的主分頁與分頁內的次分頁。
import { byId } from "./dom.ts";
import { tabForKey } from "./keys.ts";

export type TownTab = "hero" | "shop" | "forge" | "quests" | "depart" | "friends" | "ranks";

/** 同一組選單只顯示選中按鈕以 aria-controls 指向的區塊。 */
function select(nav: HTMLElement, chosen: HTMLButtonElement): void {
  for (const button of nav.querySelectorAll("button")) {
    const active = button === chosen;
    button.setAttribute("aria-selected", String(active));
    // 每組選單只有選中的分頁在 Tab 順序中，同組用方向鍵移動。
    button.tabIndex = active ? 0 : -1;
    byId(button.getAttribute("aria-controls") ?? "").hidden = !active;
  }
}

/** 綁定所有城鎮選單；切換主分頁時呼叫 onChange。 */
export function bindTownNav(onChange: (tab: TownTab) => void): void {
  for (const nav of document.querySelectorAll<HTMLElement>("[data-nav]")) {
    const buttons = [...nav.querySelectorAll("button")].filter((b) => !b.hidden);
    for (const [index, button] of buttons.entries()) {
      button.addEventListener("click", () => {
        select(nav, button);
        const tab = button.dataset.tab as TownTab | undefined;
        if (tab) onChange(tab);
      });
      button.addEventListener("keydown", (event) => {
        const next = buttons[tabForKey(event.key, index, buttons.length) ?? -1];
        if (!next) return;
        event.preventDefault();
        next.focus();
        next.click();
      });
    }
  }
}
