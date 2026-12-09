// 記在瀏覽器的偏好。儲存空間無法使用時（隱私模式、封鎖網站資料）改用預設值。

import type { LogFilter } from "./report.ts";
import type { SoundSettings } from "./sound.ts";
import { isSpareSort, type SpareSort } from "./spares.ts";

type Store = Pick<Storage, "getItem" | "setItem">;

const SOUND_KEY = "swordspire.sound-on";
const VOLUME_KEY = "swordspire.sound-volume";
const STYLE_KEY = "swordspire.report-style";
const REFILL_KEY = "swordspire.auto-refill";
const GUIDE_KEY = "swordspire.guide-open";
const FILTER_KEY = "swordspire.log-filter";
const SPARE_SORT_KEY = "swordspire.spare-sort";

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

/** 音效開關與音量（0～100）；沒有記錄或內容不合時是開、20。 */
export function loadSound(store: () => Store): SoundSettings {
  try {
    const saved = store().getItem(VOLUME_KEY);
    const volume = Number(saved);
    const valid = saved !== null && saved !== "" && Number.isInteger(volume) && volume >= 0 && volume <= 100;
    return { on: store().getItem(SOUND_KEY) !== "false", volume: valid ? volume : 20 };
  } catch {
    return { on: true, volume: 20 };
  }
}

export function saveSound(store: () => Store, sound: SoundSettings): void {
  try {
    store().setItem(SOUND_KEY, String(sound.on));
    store().setItem(VOLUME_KEY, String(sound.volume));
  } catch {
    // 只影響下次開啟時的預設值。
  }
}

/** 新手引導是否展開；玩家沒切換過（或讀不到）時用 fallback。 */
export function loadGuideOpen(store: () => Store, fallback: boolean): boolean {
  try {
    const saved = store().getItem(GUIDE_KEY);
    return saved === null ? fallback : saved === "true";
  } catch {
    return fallback;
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

/** 整備點裝備的排序方式；沒有記錄或內容不合時是攻擊高到低。 */
export function loadSpareSort(store: () => Store): SpareSort {
  try {
    const saved = store().getItem(SPARE_SORT_KEY);
    return isSpareSort(saved) ? saved : "attack";
  } catch {
    return "attack";
  }
}

export function saveSpareSort(store: () => Store, sort: SpareSort): void {
  try {
    store().setItem(SPARE_SORT_KEY, sort);
  } catch {
    // 只影響下次開啟時的預設值。
  }
}
