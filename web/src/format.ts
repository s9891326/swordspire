// 數字顯示規則：不碰 DOM，供單元測試。

/** 整數加千分位，例如 12345 → 12,345。 */
export function num(n: number): string {
  return n.toLocaleString("en-US");
}
