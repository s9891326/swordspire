// 清單重畫或按鈕停用會讓鍵盤焦點掉回頁首；先記住位置，重畫完再放回去。
import { nearestEnabled } from "./keys.ts";

const CONTROLS = "button, select, input";

type Control = HTMLButtonElement | HTMLSelectElement | HTMLInputElement;

function lost(): boolean {
  return document.activeElement === null || document.activeElement === document.body;
}

/** 記住目前焦點；回傳的函式只在焦點掉了的時候把它放回原控制項或同一區塊中最近的控制項。 */
export function rememberFocus(): () => void {
  const focused = document.activeElement;
  if (!(focused instanceof HTMLElement) || !focused.matches(CONTROLS)) return () => {};
  const area = focused.parentElement?.closest<HTMLElement>("[id]");
  if (!area) return () => {};
  const index = [...area.querySelectorAll(CONTROLS)].indexOf(focused);
  return () => {
    if (!lost() && document.activeElement !== focused) return;
    const original = focused as Control;
    if (original.isConnected && !original.disabled) {
      original.focus({ preventScroll: true });
      return;
    }
    const controls = [...area.querySelectorAll<Control>(CONTROLS)];
    const next = nearestEnabled(index, controls.map((c) => !c.disabled && c.offsetParent !== null));
    const target = next === null ? area : controls[next];
    if (target === area) area.tabIndex = -1;
    target?.focus({ preventScroll: true });
  };
}
