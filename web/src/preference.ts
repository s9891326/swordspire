// 記在瀏覽器的偏好。儲存空間無法使用時（隱私模式、封鎖網站資料）改用預設值。

type Store = Pick<Storage, "getItem" | "setItem">;

const STYLE_KEY = "swordspire.report-style";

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
