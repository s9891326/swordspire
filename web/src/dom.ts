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
