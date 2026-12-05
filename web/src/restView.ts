// 整備點畫面：本趟收穫、自己的模式，隊長可按繼續或回城。操作只送出意圖。
import { restLines } from "./character.ts";
import { byId, make, reveal } from "./dom.ts";
import type { BattleMode, Fighter, Intermission } from "./protocol.ts";
import { previewLines, progressName, stageName } from "./tower.ts";

type Send = (type: string, data: object) => void;

/** 綁定整備點的固定操作，只需呼叫一次。 */
export function bindRest(send: Send): void {
  byId<HTMLSelectElement>("rest-mode").addEventListener("change", (event) => {
    send("run.mode", { mode: (event.target as HTMLSelectElement).value as BattleMode });
  });
  byId("rest-potion").addEventListener("click", (event) => {
    // 附上畫面上的數量，重送時伺服器不會多喝一瓶。
    send("run.potion", { have: Number((event.currentTarget as HTMLElement).dataset.have) });
  });
  byId("rest-continue").addEventListener("click", () => send("run.continue", {}));
  byId("rest-advance").addEventListener("click", () => send("run.advance", {}));
  byId("rest-return").addEventListener("click", () => send("run.return", {}));
}

export interface RestView {
  rest: Intermission | null;
  /** 自己的角色；顯示自己目前的模式。 */
  me: Fighter | undefined;
  /** 單人出戰或自己是隊長。 */
  leader: boolean;
  connected: boolean;
  /** 隊長還要等多少毫秒才能按繼續。 */
  delayMs: number;
  /** 「連續推進」最多打的關數。 */
  advanceStages: number;
}

/** 重畫整備點；不在整備點時隱藏。 */
export function renderRest(view: RestView): void {
  const { rest } = view;
  const panel = byId("rest");
  const appeared = Boolean(panel.hidden);
  panel.hidden = rest === null;
  if (!rest) return;
  byId("rest-title").textContent = `整備點：${progressName(rest.cleared)}已通過`;
  byId("rest-haul").replaceChildren(...restLines(rest).map((line) => make("li", "", line)));
  const next = [
    ...(rest.upcoming ? previewLines("下一關", rest.upcoming) : []),
    ...(rest.opened ? ["新的一層開放了！回城後可在出發分頁選擇起始關。", ...previewLines("新的一層", rest.opened)] : []),
  ];
  byId("rest-next").replaceChildren(...next.map((line) => make("li", "", line)));
  const mode = byId<HTMLSelectElement>("rest-mode");
  if (view.me?.mode) mode.value = view.me.mode;
  mode.disabled = !view.connected;
  const potion = byId<HTMLButtonElement>("rest-potion");
  const full = Boolean(view.me && view.me.hp >= view.me.max_hp);
  potion.dataset.have = String(rest.potions);
  const icon = make("span", "icon", "🧪");
  icon.setAttribute("aria-hidden", "true");
  const label = rest.potions === 0 ? "沒有回復藥水" : full ? "HP 已滿" : "喝回復藥水";
  potion.replaceChildren(icon, `${label}（剩 ${rest.potions}）`);
  potion.disabled = !view.connected || full || rest.potions === 0;
  byId("rest-wait").hidden = view.leader;
  byId("rest-actions").hidden = !view.leader;
  byId<HTMLButtonElement>("rest-continue").textContent = rest.next > 0 ? `繼續下一關（${stageName(rest.next)}）` : "已到本層最後一關";
  byId<HTMLButtonElement>("rest-continue").disabled = !view.connected || view.delayMs > 0 || rest.next === 0;
  const advance = byId<HTMLButtonElement>("rest-advance");
  advance.textContent = `連續推進 ${view.advanceStages} 關`;
  advance.disabled = !view.connected || view.delayMs > 0 || rest.next === 0;
  byId<HTMLButtonElement>("rest-return").disabled = !view.connected;
  reveal(panel, appeared);
}
