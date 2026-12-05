// 記在瀏覽器的偏好。儲存空間無法使用時（隱私模式、封鎖網站資料）改用預設值。

import type { LogFilter } from "./report.ts";

type Store = Pick<Storage, "getItem" | "setItem">;

const STYLE_KEY = "swordspire.report-style";
const REFILL_KEY = "swordspire.auto-refill";
const GUIDE_KEY = "swordspire.guide-open";
const FILTER_KEY = "swordspire.log-filter";

export function loadStyle(store: () => Store, fallback: string): string {
  try {
    return store().getItem(STYLE_KEY) || fallback;
  } catch {
    return fallback;
  }
}

export function saveStyle(store: () => Store, style: string): void {
  try {
    store().setItem(STYLE_KEY, style);
  } catch {
    // 只影響下次開啟時的預設值。
  }
}

/** 自動補給門檻（HP 百分比）；沒有記錄或不在可選值中時是 0（關閉）。 */
export function loadRefill(store: () => Store, choices: number[]): number {
  try {
    const saved = Number(store().getItem(REFILL_KEY));
    return choices.includes(saved) ? saved : 0;
  } catch {
    return 0;
  }
}

export function saveRefill(store: () => Store, percent: number): void {
  try {
    store().setItem(REFILL_KEY, String(percent));
  } catch {
    // 只影響下次開啟時的預設值。
  }
}

/** 新手引導是否展開；沒有記錄時展開。 */
export function loadGuideOpen(store: () => Store): boolean {
  try {
    return store().getItem(GUIDE_KEY) !== "false";
  } catch {
    return true;
  }
}

export function saveGuideOpen(store: () => Store, open: boolean): void {
  try {
    store().setItem(GUIDE_KEY, String(open));
  } catch {
    // 只影響下次開啟時的預設值。
  }
}

/** 戰報篩選；沒有記錄時顯示全部。 */
export function loadFilter(store: () => Store): LogFilter {
  try {
    return store().getItem(FILTER_KEY) === "key" ? "key" : "all";
  } catch {
    return "all";
  }
}

export function saveFilter(store: () => Store, filter: LogFilter): void {
  try {
    store().setItem(FILTER_KEY, filter);
  } catch {
    // 只影響下次開啟時的預設值。
  }
}
