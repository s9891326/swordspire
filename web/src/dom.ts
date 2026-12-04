export function byId<T extends HTMLElement = HTMLElement>(id: string): T {
  const element = document.getElementById(id);
  if (!element) throw new Error(`頁面缺少 #${id}`);
  return element as T;
}

/** 面板剛出現時捲到看得見的位置；手機上整頁捲動，新面板可能在畫面外。 */
export function reveal(element: HTMLElement, appeared: boolean): void {
  if (appeared && !element.hidden) element.scrollIntoView({ block: "nearest" });
}

/** 建立元素；文字一律以 textContent 寫入，不解析 HTML。 */
export function make(tag: string, className: string, text = ""): HTMLElement {
  const element = document.createElement(tag);
  element.className = className;
  element.textContent = text;
  return element;
}

export function actionButton(label: string, onClick: () => void, disabled = false): HTMLButtonElement {
  const button = document.createElement("button");
  button.type = "button";
  button.textContent = label;
  button.disabled = disabled;
  button.addEventListener("click", onClick);
  return button;
}

/** 道具、裝備、配方與任務共用的卡片：名稱、說明、操作與停用原因（空字串時不佔版面）。 */
export function card(title: string, details: string[], controls: HTMLElement[] = [], reason = ""): HTMLElement {
  const item = make("li", "card");
  item.append(make("strong", "card-title", title), ...details.map((line) => make("small", "card-detail", line)));
  if (controls.length > 0) {
    const row = make("div", "card-actions");
    row.append(...controls);
    item.append(row);
  }
  item.append(make("small", "card-reason", reason));
  return item;
}

export function setReason(item: HTMLElement, reason: string): void {
  const line = item.querySelector(".card-reason");
  if (line) line.textContent = reason;
}

export function fillCards(id: string, cards: HTMLElement[], empty: string): void {
  byId(id).replaceChildren(...(cards.length > 0 ? cards : [make("li", "empty", empty)]));
}
