// 城鎮的主分頁與分頁內的次分頁。
import { byId } from "./dom.ts";

export type TownTab = "hero" | "shop" | "forge" | "quests" | "depart";

/** 同一組選單只顯示選中按鈕以 aria-controls 指向的區塊。 */
function select(nav: HTMLElement, chosen: HTMLButtonElement): void {
  for (const button of nav.querySelectorAll("button")) {
    const active = button === chosen;
    button.setAttribute("aria-selected", String(active));
    byId(button.getAttribute("aria-controls") ?? "").hidden = !active;
  }
}

/** 綁定所有城鎮選單；切換主分頁時呼叫 onChange。 */
export function bindTownNav(onChange: (tab: TownTab) => void): void {
  for (const nav of document.querySelectorAll<HTMLElement>("[data-nav]")) {
    for (const button of nav.querySelectorAll("button")) {
      button.addEventListener("click", () => {
        select(nav, button);
        const tab = button.dataset.tab as TownTab | undefined;
        if (tab) onChange(tab);
      });
    }
  }
}
