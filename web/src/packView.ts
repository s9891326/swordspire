// 圖示背包（UI-13）：一種道具一格，滑鼠移上、鍵盤聚焦或點選時顯示說明。
import type { ItemTile } from "./character.ts";
import { byId, make } from "./dom.ts";
import { itemIcon } from "./itemIcon.ts";
import { placeTip } from "./tooltip.ts";

const svgNS = "http://www.w3.org/2000/svg";

/** 背包分成「消耗品」與「素材」兩區，各一個格子表。 */
export function renderPack(tiles: ItemTile[], onLock: (id: string, locked: boolean) => void): void {
  const fill = (id: string, group: ItemTile[], empty: string) =>
    byId(id).replaceChildren(...(group.length > 0 ? group.map((t) => tileElement(t, onLock)) : [make("li", "empty", empty)]));
  fill("sheet-items", tiles.filter((t) => t.kind !== "material"), "沒有消耗品");
  fill("sheet-materials", tiles.filter((t) => t.kind === "material"), "沒有素材");
}

function tileElement(tile: ItemTile, onLock: (id: string, locked: boolean) => void): HTMLElement {
  const item = make("li", tile.locked ? "item-tile is-locked" : "item-tile");
  const button = document.createElement("button");
  button.type = "button";
  button.setAttribute("aria-label", tile.label);
  const icon = itemIcon(tile.id, tile.kind);
  const svg = document.createElementNS(svgNS, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("class", `item-icon tone-${icon.tone}`);
  const path = document.createElementNS(svgNS, "path");
  path.setAttribute("d", icon.path);
  svg.append(path);
  const count = make("span", "item-count", tile.count);
  button.append(svg, count);

  const tip = make("div", "item-tip");
  tip.id = `item-tip-${tile.id}`;
  tip.setAttribute("role", "tooltip");
  tip.hidden = true;
  tip.append(make("strong", "", tile.name), ...tile.lines.map((line) => make("span", "", line)));
  button.setAttribute("aria-describedby", tip.id);

  const show = () => {
    hideTips();
    tip.hidden = false;
    position(button, tip);
  };
  const hide = () => {
    tip.hidden = true;
  };
  // 觸控放開時也會送出 pointerleave，只讓滑鼠與筆靠移入移出開關。
  button.addEventListener("pointerenter", (event) => {
    if (event.pointerType !== "touch") show();
  });
  button.addEventListener("pointerleave", (event) => {
    if (event.pointerType !== "touch") hide();
  });
  button.addEventListener("focus", show);
  button.addEventListener("blur", hide);
  button.addEventListener("click", show);
  // 鎖頭是獨立的按鈕：鎖定的道具不能賣出，也不會被製作與強化消耗。
  const lock = document.createElement("button");
  lock.type = "button";
  lock.className = "item-lock";
  lock.textContent = tile.locked ? "🔒" : "🔓";
  lock.setAttribute("aria-pressed", String(tile.locked));
  lock.setAttribute("aria-label", `${tile.locked ? "解鎖" : "鎖定"}${tile.name}`);
  lock.addEventListener("click", () => onLock(tile.id, !tile.locked));
  tip.append(make("span", "", tile.locked ? "已鎖定：不能賣出，也不會被製作與強化消耗" : "未鎖定"));
  item.append(button, tip, lock);
  return item;
}

function position(anchor: HTMLElement, tip: HTMLElement): void {
  const view = document.documentElement;
  const at = placeTip(
    anchor.getBoundingClientRect(),
    { width: tip.offsetWidth, height: tip.offsetHeight },
    { width: view.clientWidth, height: view.clientHeight },
  );
  tip.style.left = `${at.left}px`;
  tip.style.top = `${at.top}px`;
}

function hideTips(): void {
  for (const tip of document.querySelectorAll<HTMLElement>(".item-tip:not([hidden])")) tip.hidden = true;
}

/** 按 Escape 或點格子外收合；捲動與改變視窗大小時跟著格子移動。只需呼叫一次。 */
export function bindPack(): void {
  document.addEventListener("click", (event) => {
    if (!(event.target as Element).closest(".item-tile")) hideTips();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") hideTips();
  });
  const follow = () => {
    for (const tip of document.querySelectorAll<HTMLElement>(".item-tip:not([hidden])")) {
      const anchor = tip.previousElementSibling;
      if (anchor instanceof HTMLElement) position(anchor, tip);
    }
  };
  document.addEventListener("scroll", follow, { capture: true, passive: true });
  window.addEventListener("resize", follow);
}
