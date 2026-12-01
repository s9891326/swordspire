// 捲動戰報：停在最底端時跟著新訊息捲動，往回捲看時維持原位。
import { byId, make } from "./dom.ts";
import type { Line } from "./protocol.ts";

/** 距離底端在此範圍內視為停在底端（像素）。 */
const BOTTOM_SLACK = 8;

function atBottom(log: HTMLElement): boolean {
  return log.scrollHeight - log.scrollTop - log.clientHeight <= BOTTOM_SLACK;
}

function row(line: Line): HTMLElement {
  const element = make("p", `line ${line.category}`, line.text);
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

/** 整批換掉戰報（進場與換風格）。往回捲看時讓畫面最上方的那一行留在原處。 */
export function replaceLines(lines: Line[]): void {
  const log = byId("log");
  const rows = () => Array.from(log.children) as HTMLElement[];
  const follow = atBottom(log);
  const top = log.getBoundingClientRect().top;
  const anchor = rows().find((r) => r.getBoundingClientRect().bottom > top);
  const offset = anchor ? anchor.getBoundingClientRect().top - top : 0;

  log.replaceChildren(...lines.map(row));

  const same = anchor && rows().find((r) => r.dataset.seq === anchor.dataset.seq);
  if (follow || !same) {
    log.scrollTop = log.scrollHeight;
  } else {
    log.scrollTop += same.getBoundingClientRect().top - top - offset;
  }
}

export function clearLines(): void {
  byId("log").replaceChildren();
}
