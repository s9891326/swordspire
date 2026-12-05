// 提示框的擺放位置：不碰 DOM，供單元測試。

export interface Size {
  width: number;
  height: number;
}

const gap = 6;

/** 放在錨點下方置中；下方放不下改放上方，並且不超出畫面。 */
export function placeTip(
  anchor: { left: number; top: number; bottom: number; width: number },
  tip: Size,
  view: Size,
): { left: number; top: number } {
  const clamp = (v: number, max: number) => Math.max(gap, Math.min(v, max - gap));
  const below = anchor.bottom + gap;
  const above = anchor.top - gap - tip.height;
  const top = below + tip.height + gap <= view.height || above < gap ? below : above;
  return {
    left: clamp(anchor.left + anchor.width / 2 - tip.width / 2, view.width - tip.width),
    top: clamp(top, view.height - tip.height),
  };
}
