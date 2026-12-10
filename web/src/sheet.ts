// 城鎮的角色列與「角色」分頁。
import {
  baseStats,
  equipmentGroups,
  type EquipmentRow,
  type GearSort,
  gearSortNames,
  itemTiles,
  loadoutTitle,
  type PackSort,
  packSortNames,
  profileSections,
  skillRows,
} from "./character.ts";
import { actionButton, byId, card, fillCards, make } from "./dom.ts";
import { moveDetail } from "./moveView.ts";
import { renderPack } from "./packView.ts";
import type { Character, Slot } from "./protocol.ts";
import { pointsView, roleBar } from "./town.ts";

export interface SheetActions {
  equip(id: number, slot: Slot | ""): void;
  loadout(skills: string[]): void;
  dismantle(id: number): void;
  /** 鎖定或解鎖一件裝備或一種道具。 */
  lock(target: { equipmentId: number } | { itemId: string }, locked: boolean): void;
}

// 整理方式只在這個分頁內記著；重新整理頁面後回到取得順序。
let packSort: PackSort = "default";
let gearSort: GearSort = "default";
let last: { c: Character; actions: SheetActions } | null = null;

/** 綁定背包與裝備的整理選單，只需呼叫一次。 */
export function bindSort(): void {
  const fill = <T extends string>(id: string, names: Record<T, string>, set: (v: T) => void) => {
    const select = byId<HTMLSelectElement>(id);
    select.replaceChildren(...Object.entries(names).map(([value, label]) => new Option(label as string, value)));
    select.addEventListener("change", () => {
      set(select.value as T);
      if (last) renderSheet(last.c, last.actions);
    });
  };
  fill("pack-sort", packSortNames, (v) => (packSort = v));
  fill("gear-sort", gearSortNames, (v) => (gearSort = v));
}

export function renderSheet(c: Character, actions: SheetActions): void {
  last = { c, actions };
  renderRoleBar(c);
  byId("sheet-strength").textContent = `力量 ${c.strength}`;
  byId("sheet-agility").textContent = `敏捷 ${c.agility}`;
  byId("sheet-vitality").textContent = `體力 ${c.vitality}`;
  byId("sheet-spirit").textContent = `精神 ${c.spirit}`;
  byId("sheet-luck").textContent = `幸運 ${c.luck}`;
  for (const attribute of ["strength", "agility", "vitality", "spirit", "luck"] as const) {
    byId(`help-${attribute}`).textContent = c.attribute_help[attribute];
  }
  const left = pointsView(c.unspent_points);
  byId("points-left").textContent = left.badge;
  byId("points-left").hidden = left.badge === "";
  byId("sheet-points").textContent = left.note;
  byId("sheet-points").hidden = left.note === "";
  for (const button of document.querySelectorAll<HTMLButtonElement>("[data-attribute]")) button.hidden = !left.plus;
  byId("sheet-loadout").textContent = loadoutTitle(c);
  const basic = make("li", "skill");
  basic.append(make("span", "", c.basic_attack.name), moveDetail(c.basic_attack));
  byId("sheet-skills").replaceChildren(
    basic,
    ...skillRows(c).map((row, index) => {
      const item = make("li", row.locked ? "skill locked" : "skill");
      const label = make("span", "", row.text);
      if (row.reason) label.append(make("small", "card-reason", row.reason));
      item.append(label);
      const action = row.action;
      if (action) item.append(actionButton(action.label, () => actions.loadout(action.skills), action.disabled));
      const info = c.skills[index]?.info;
      if (info) item.append(moveDetail(info));
      return item;
    }),
  );
  byId("sheet-derived").replaceChildren(
    ...[...baseStats(c), ...(c.derived ?? [])].map((d) => {
      const item = make("li", "derived");
      item.tabIndex = 0;
      item.append(make("span", "derived-name", d.name), make("strong", "derived-value", d.value), make("small", "derived-cap", d.cap === "無上限" ? "" : `／${d.cap}`), make("span", "derived-note", d.note));
      return item;
    }),
  );
  byId("town-profile").replaceChildren(
    ...profileSections(c).map((section) => {
      const box = make("div", "profile-card");
      const list = make("ul", "profile");
      list.setAttribute("aria-label", section.title);
      list.append(...section.lines.map((line) => make("li", "", line)));
      box.append(make("h3", "", section.title), list);
      return box;
    }),
  );
  renderPack(itemTiles(c, packSort), (id, locked) => actions.lock({ itemId: id }, locked));
  const gear = equipmentGroups(c, gearSort);
  const gearCard = (row: EquipmentRow) => {
    const buttons = row.actions.map((action) => {
      const slot = action.slot;
      const run =
        action.lock !== undefined
          ? () => actions.lock({ equipmentId: row.id }, action.lock as boolean)
          : slot === undefined
            ? () => actions.dismantle(row.id)
            : () => actions.equip(row.id, slot);
      return actionButton(action.label, run, action.disabled);
    });
    return card(row.title, row.details, buttons, row.reason);
  };
  fillCards("sheet-equipment", gear.worn.map(gearCard), "身上沒有裝備");
  fillCards("sheet-stored", gear.stored.map(gearCard), "背包裡沒有裝備");
}

function renderRoleBar(c: Character): void {
  const bar = roleBar(c);
  byId("sheet-name").textContent = bar.title;
  byId("sheet-title").textContent = c.title;
  byId("sheet-title").hidden = !c.title;
  byId("sheet-level").textContent = bar.level;
  byId("sheet-exp-text").textContent = bar.exp;
  const exp = byId<HTMLProgressElement>("sheet-exp");
  exp.max = bar.expMax;
  exp.value = bar.expValue;
  byId("sheet-coins").textContent = bar.coins;
  byId("sheet-badge").textContent = bar.badge;
  byId("sheet-badge").hidden = bar.badge === "";
}
