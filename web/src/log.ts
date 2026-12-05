// 捲動戰報：停在最底端時跟著新訊息捲動，往回捲看時維持原位。
import { byId, make } from "./dom.ts";
import type { Line } from "./protocol.ts";
import { isDivider, lineClass, type LogFilter, segments } from "./report.ts";

/** 距離底端在此範圍內視為停在底端（像素）。 */
const BOTTOM_SLACK = 8;

function atBottom(log: HTMLElement): boolean {
  return log.scrollHeight - log.scrollTop - log.clientHeight <= BOTTOM_SLACK;
}

function row(line: Line): HTMLElement {
  const element = make(isDivider(line) ? "h4" : "p", lineClass(line));
  element.append(...segments(line).map((s) => (s.damage ? make("strong", "damage", s.text) : document.createTextNode(s.text))));
  element.dataset.seq = String(line.seq);
  return element;
}

export function appendLines(lines: Line[]): void {
  if (lines.length === 0) return;
  const log = byId("log");
  const follow = atBottom(log);
  log.append(...lines.map(row));
  if (follow) log.scrollTop = log.scrollHeight;
}

/** 改變戰報內容。往回捲看時讓畫面最上方的那一行（被濾掉時是它之後的第一行）留在原處。 */
function keepPosition(change: (log: HTMLElement) => void): void {
  const log = byId("log");
  const visible = () => (Array.from(log.children) as HTMLElement[]).filter((r) => r.offsetHeight > 0);
  const follow = atBottom(log);
  const top = log.getBoundingClientRect().top;
  const anchor = visible().find((r) => r.getBoundingClientRect().bottom > top);
  const offset = anchor ? anchor.getBoundingClientRect().top - top : 0;

  change(log);

  const same = anchor && visible().find((r) => Number(r.dataset.seq) >= Number(anchor.dataset.seq));
  if (follow || !same) {
    log.scrollTop = log.scrollHeight;
  } else {
    log.scrollTop += same.getBoundingClientRect().top - top - offset;
  }
}

/** 整批換掉戰報（進場與換風格）。 */
export function replaceLines(lines: Line[]): void {
  keepPosition((log) => log.replaceChildren(...lines.map(row)));
}

/** 切換「全部」與「重點」；被濾掉的行留在畫面結構中，由樣式隱藏。 */
export function filterLines(filter: LogFilter): void {
  keepPosition((log) => (log.dataset.filter = filter));
  for (const button of document.querySelectorAll<HTMLButtonElement>("[data-log-filter]")) {
    button.setAttribute("aria-pressed", String(button.dataset.logFilter === filter));
  }
}

export function clearLines(): void {
  byId("log").replaceChildren();
}
