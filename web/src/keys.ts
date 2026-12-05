// 鍵盤操作的規則。不碰 DOM，供單元測試。

/** 分頁列中按下 key 後應選的分頁索引；不是分頁導覽鍵時回傳 null。 */
export function tabForKey(key: string, index: number, count: number): number | null {
  switch (key) {
    case "ArrowRight":
    case "ArrowDown":
      return (index + 1) % count;
    case "ArrowLeft":
    case "ArrowUp":
      return (index - 1 + count) % count;
    case "Home":
      return 0;
    case "End":
      return count - 1;
    default:
      return null;
  }
}

/** 重畫後焦點要放的控制項：離原位置最近且可用的那個（同距離取後者）；都不可用時回傳 null。 */
export function nearestEnabled(index: number, enabled: boolean[]): number | null {
  const start = Math.min(index, enabled.length - 1);
  for (let distance = 0; distance < enabled.length; distance++) {
    for (const candidate of [start + distance, start - distance]) {
      if (enabled[candidate]) return candidate;
    }
  }
  return null;
}
