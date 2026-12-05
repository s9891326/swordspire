// 捲動戰報：停在最底端時跟著新訊息捲動，往回捲看時維持原位。
import { byId, make } from "./dom.ts";
import { num } from "./format.ts";
import { moveButton } from "./moveView.ts";
import type { Line } from "./protocol.ts";
import { isDivider, lineClass, linesFrom, type LogFilter, segments } from "./report.ts";

/** 距離底端在此範圍內視為停在底端（像素）。 */
const BOTTOM_SLACK = 8;

function atBottom(log: HTMLElement): boolean {
  return log.scrollHeight - log.scrollTop - log.clientHeight <= BOTTOM_SLACK;
}

/** 玩家清除後，序號小於它的行不再顯示；新的一趟歸零。 */
let from = 0;

/** 目前這一關的分隔標題。 */
function currentStage(log: HTMLElement): HTMLElement | undefined {
  return Array.from(log.querySelectorAll<HTMLElement>(".divider")).at(-1);
}

/** 目前這一關之前沒有可清除的行時停用清除鈕。 */
function updateClear(): void {
  const log = byId("log");
  const stage = currentStage(log);
  byId<HTMLButtonElement>("log-clear").disabled = !stage || stage === log.firstElementChild;
}

function row(line: Line): HTMLElement {
  const element = make(isDivider(line) ? "h4" : "p", lineClass(line));
  element.append(
    ...segments(line).map((s) => {
      if (s.damage) return make("strong", "damage", num(Number(s.text)));
      return s.move ? moveButton(s.move, s.text) : document.createTextNode(s.text);
    }),
  );
  element.dataset.seq = String(line.seq);
  return element;
}

/**
 * 戰報填滿剩餘高度，敵人卡、預兆與整備點一變動它的高度就跟著變。
 * 變動前停在最底端的話，change 之後仍停在最底端。
 */
export function stayAtBottom(change: () => void): void {
  const log = byId("log");
  const follow = atBottom(log);
  change();
  if (follow) log.scrollTop = log.scrollHeight;
}

export function appendLines(lines: Line[]): void {
  if (lines.length === 0) return;
  const log = byId("log");
  const follow = atBottom(log);
  log.append(...linesFrom(lines, from).map(row));
  if (follow) log.scrollTop = log.scrollHeight;
  updateClear();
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
  keepPosition((log) => log.replaceChildren(...linesFrom(lines, from).map(row)));
  updateClear();
}

/** 切換「全部」與「重點」；被濾掉的行留在畫面結構中，由樣式隱藏。 */
export function filterLines(filter: LogFilter): void {
  keepPosition((log) => (log.dataset.filter = filter));
  for (const button of document.querySelectorAll<HTMLButtonElement>("[data-log-filter]")) {
    button.setAttribute("aria-pressed", String(button.dataset.logFilter === filter));
  }
}

export function clearLines(): void {
  from = 0;
  byId("log").replaceChildren();
  updateClear();
}

/** 清掉目前這一關之前的戰報，只留這一關。換風格重送時同樣不顯示。 */
export function clearEarlierStages(): void {
  const stage = currentStage(byId("log"));
  if (!stage) return;
  from = Number(stage.dataset.seq);
  keepPosition((log) => {
    while (log.firstElementChild && log.firstElementChild !== stage) log.firstElementChild.remove();
  });
  updateClear();
}
