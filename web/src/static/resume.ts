// 爬塔中重新整理網頁後接回隊長的隊伍（WEB-07）。資料放在 sessionStorage，只屬於這個分頁。
const CODE = "swordspire.run";
const LEFT_AT = "swordspire.run-left";
/** 隊長保留位置的時限（毫秒），同 content/rules/combat.yaml 的 reconnect_ticks。 */
export const RESUME_MS = 60_000;

type Store = Pick<Storage, "getItem" | "setItem" | "removeItem">;

/** 記住正在爬塔的隊伍；空字串代表已經結束。 */
export function remember(store: Store, code: string): void {
  store.removeItem(LEFT_AT);
  if (code === "") store.removeItem(CODE);
  else store.setItem(CODE, code);
}

/** 離開頁面時記下時間。 */
export function markLeft(store: Store, now: number): void {
  if (store.getItem(CODE)) store.setItem(LEFT_AT, String(now));
}

/** 取出仍可接回的隊伍，沒有時回傳空字串。 */
export function takeResume(store: Store, now: number): string {
  const code = store.getItem(CODE) ?? "";
  const left = Number(store.getItem(LEFT_AT) ?? now); // 分頁當掉時沒有記下時間，仍然試著接回
  remember(store, "");
  return now - left < RESUME_MS ? code : "";
}
