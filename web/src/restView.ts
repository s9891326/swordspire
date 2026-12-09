// 整備點畫面：本趟收穫、自己的模式，隊長可按繼續或回城。操作只送出意圖。
import { storage } from "./app.ts";
import { gearLines, restLines } from "./character.ts";
import { byId, make, reveal } from "./dom.ts";
import { loadSpareSort, saveSpareSort } from "./preference.ts";
import type { BattleMode, Fighter, Intermission, Spare } from "./protocol.ts";
import { isSpareSort, sortSpares, spareDurability, spareSorts, spareTag } from "./spares.ts";
import { progressName, stageName } from "./tower.ts";

type Send = (type: string, data: object) => void;

let spareSort = loadSpareSort(storage);
/** 最近一次畫出的整備點，換排序時用它重畫清單。 */
let shown: { rest: Intermission; connected: boolean } | null = null;

/** 綁定整備點的固定操作，只需呼叫一次。 */
export function bindRest(send: Send): void {
  byId<HTMLSelectElement>("rest-mode").addEventListener("change", (event) => {
    send("run.mode", { mode: (event.target as HTMLSelectElement).value as BattleMode });
  });
  byId("rest-potion").addEventListener("click", (event) => {
    // 附上畫面上的數量，重送時伺服器不會多喝一瓶。
    send("run.potion", { have: Number((event.currentTarget as HTMLElement).dataset.have) });
  });
  // 附上裝備編號，重送時換上的仍是同一件裝備。
  byId("rest-spares").addEventListener("click", (event) => {
    const button = (event.target as HTMLElement).closest<HTMLButtonElement>("button[data-equipment]");
    if (button) send("run.equip", { equipment_id: Number(button.dataset.equipment), slot: button.dataset.slot });
  });
  const sort = byId<HTMLSelectElement>("rest-spare-sort");
  sort.replaceChildren(...spareSorts.map((s) => new Option(s.label, s.value)));
  sort.value = spareSort;
  sort.addEventListener("change", () => {
    if (!isSpareSort(sort.value)) return;
    spareSort = sort.value;
    saveSpareSort(storage, spareSort);
    if (shown) renderGear(shown.rest, shown.connected);
  });
  const gearBox = byId<HTMLDialogElement>("rest-gear-box");
  byId("rest-gear-open").addEventListener("click", () => gearBox.showModal());
  byId("rest-gear-close").addEventListener("click", () => gearBox.close());
  // 點到對話框外的背景也關閉。
  gearBox.addEventListener("click", (event) => {
    if (event.target === gearBox) gearBox.close();
  });
  byId("rest-continue").addEventListener("click", () => send("run.continue", {}));
  byId("rest-advance").addEventListener("click", () => send("run.advance", {}));
  byId("rest-return").addEventListener("click", () => send("run.return", {}));
  bindRetreat(send);
}

/** 戰鬥中的撤退鈕：按一次要求確認，3 秒內再按一次才送出。 */
function bindRetreat(send: Send): void {
  const button = byId<HTMLButtonElement>("battle-retreat");
  let armed: ReturnType<typeof setTimeout> | undefined;
  const disarm = () => {
    clearTimeout(armed);
    armed = undefined;
    button.textContent = "撤退";
  };
  button.addEventListener("click", () => {
    if (armed === undefined) {
      button.textContent = "再按一次確定撤退（晶幣失去一半）";
      armed = setTimeout(disarm, 3000);
      return;
    }
    disarm();
    send("run.retreat", {});
  });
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

/** 整備點的裝備：目前的武器與耐久，以及背包裡可以換上的主手武器與副手。 */
function renderGear(rest: Intermission, connected: boolean): void {
  shown = { rest, connected };
  const gear = rest.gear;
  byId("rest-gear-open").hidden = !gear;
  if (!gear) {
    const box = byId<HTMLDialogElement>("rest-gear-box");
    if (box.open) box.close();
    return;
  }
  byId("rest-gear").replaceChildren(...gearLines(gear).map((line) => make("li", gear.weapon.low || gear.weapon.broken ? "low" : "", line)));
  const spares = sortSpares(gear.spares, spareSort).map((s) => spareRow(s, connected));
  (byId("rest-spare-sort").parentElement as HTMLElement).hidden = spares.length < 2;
  byId("rest-spares").replaceChildren(...(spares.length > 0 ? spares : [make("li", "empty", "背包裡沒有可換的武器或副手（本趟收穫要回城後才能使用）。")]));
}

/** 可換上清單的一列：名稱與種類、攻擊、防禦、耐久、換上。 */
function spareRow(s: Spare, connected: boolean): HTMLElement {
  const item = make("li", "spare");
  const title = make("span", "spare-name");
  title.append(make("strong", "", s.name), make("span", "tag", spareTag(s)));
  const stat = (label: string, value: string) => {
    const cell = make("span", "stat");
    cell.append(make("small", "", label), make("span", "", value));
    return cell;
  };
  const button = make("button", "", "換上") as HTMLButtonElement;
  button.type = "button";
  button.dataset.equipment = String(s.equipment_id);
  button.dataset.slot = s.slot;
  button.disabled = !connected;
  button.setAttribute("aria-label", `換上${s.name}`);
  item.append(title, stat("攻擊", String(s.attack)), stat("防禦", String(s.defense)), stat("耐久", spareDurability(s)), button);
  return item;
}

/** 重畫整備點；不在整備點時隱藏。 */
export function renderRest(view: RestView): void {
  const { rest } = view;
  const panel = byId("rest");
  const appeared = Boolean(panel.hidden);
  panel.hidden = rest === null;
  if (!rest) return;
  byId("rest-title").textContent = `整備點：${progressName(rest.cleared)}已通過`;
  const lines = [...restLines(rest), ...(rest.opened ? ["新的一層開放了！回城後可在出發分頁選擇起始關。"] : [])];
  byId("rest-haul").replaceChildren(...lines.map((line) => make("li", "", line)));
  renderGear(rest, view.connected);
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
