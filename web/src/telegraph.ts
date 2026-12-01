// 敵方預兆與倒數。
import { byId, make } from "./dom.ts";
import { type Anchor, secondsLeft, type Telegraph } from "./state.ts";

interface Row {
  countdown: HTMLElement;
  impactTick: number;
}

let rows: Row[] = [];
let shown = "[]";

/** 內容有變化時才重建，避免螢幕閱讀器重複朗讀。 */
export function renderTelegraphs(list: Telegraph[]): void {
  const key = JSON.stringify(list);
  if (key === shown) return;
  shown = key;
  rows = [];
  byId("telegraphs").replaceChildren(
    ...list.map((t) => {
      const element = make("div", "telegraph");
      const countdown = make("span", "countdown");
      countdown.setAttribute("aria-hidden", "true");
      element.append(
        make("span", "warning-text", `⚠ ${t.text}`),
        make("span", "detail", `${t.actor}「${t.skill}」→ ${t.target}`),
        countdown,
      );
      rows.push({ countdown, impactTick: t.impactTick });
      return element;
    }),
  );
}

export function updateCountdowns(anchor: Anchor, now: number, tickMs: number): void {
  for (const r of rows) {
    r.countdown.textContent = `${secondsLeft(r.impactTick, anchor, now, tickMs).toFixed(1)} 秒`;
  }
}
