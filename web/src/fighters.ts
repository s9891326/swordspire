// 參戰者卡片。卡片只建立一次，之後更新內容，血條的過場動畫才不會中斷。
import { byId, make } from "./dom.ts";
import { num } from "./format.ts";
import type { Fighter } from "./protocol.ts";
import { lockText, modeName, partText, percent, PLAYER_TEAM, statusText, strikeText, weaponText } from "./state.ts";

interface Card {
  root: HTMLElement;
  name: HTMLElement;
  level: HTMLElement;
  mode: HTMLElement;
  status: HTMLElement;
  parts: HTMLElement;
  weapon: HTMLElement;
  lock: HTMLElement;
  strike: HTMLElement;
  hp: Bar;
  sp: Bar;
}

interface Bar {
  root: HTMLElement;
  fill: HTMLElement;
  value: HTMLElement;
}

const cards = new Map<string, Card>();

function makeBar(kind: string, label: string): Bar {
  const root = make("div", `bar ${kind}`);
  const track = make("div", "track");
  const fill = make("div", "fill");
  const value = make("span", "value");
  track.append(fill);
  root.append(make("span", "label", label), track, value);
  return { root, fill, value };
}

function makeCard(): Card {
  const root = make("article", "fighter");
  const head = make("div", "head");
  const level = make("span", "level");
  const name = make("strong", "name");
  const mode = make("span", "mode");
  const status = make("span", "status");
  head.append(level, name, status, mode);
  const parts = make("ul", "parts");
  const hp = makeBar("hp", "HP");
  const sp = makeBar("sp", "SP");
  const weapon = make("p", "weapon");
  const lock = make("p", "lock");
  const strike = make("p", "strike");
  root.append(head, hp.root, sp.root, weapon, parts, lock, strike);
  return { root, name, level, mode, status, parts, weapon, lock, strike, hp, sp };
}

function setBar(bar: Bar, value: number, max: number): void {
  bar.root.hidden = max <= 0;
  bar.fill.style.width = `${percent(value, max)}%`;
  bar.value.textContent = `${num(value)}/${num(max)}`;
}

function setLine(line: HTMLElement, text: string): void {
  line.textContent = text;
  line.hidden = text === "";
}

export function clearFighters(): void {
  cards.clear();
  byId("allies").replaceChildren();
  byId("enemies").replaceChildren();
}

/** you 是自己角色的 ID。 */
export function renderFighters(fighters: Fighter[], you: string): void {
  // 中途離場（逃跑）的參戰者不在清單裡，移除它的卡片。
  for (const [id, card] of cards) {
    if (fighters.some((f) => f.id === id)) continue;
    card.root.remove();
    cards.delete(id);
  }
  for (const f of fighters) {
    let card = cards.get(f.id);
    if (!card) {
      card = makeCard();
      cards.set(f.id, card);
      byId(f.team === PLAYER_TEAM ? "allies" : "enemies").append(card.root);
    }
    card.name.textContent = f.name;
    card.level.textContent = f.level ? `Lv.${f.level}` : "";
    card.level.hidden = !f.level;
    card.mode.textContent = f.mode ? modeName(f.mode) : "";
    card.mode.hidden = !f.mode;
    card.status.textContent = statusText(f);
    setLine(card.weapon, weaponText(f));
    card.weapon.classList.toggle("low", Boolean(f.weapon?.low || f.weapon?.broken));
    card.parts.hidden = !f.parts?.length;
    card.parts.replaceChildren(
      ...(f.parts ?? []).map((p) => make("li", p.broken ? "part broken" : "part", partText(p))),
    );
    const enemy = f.team !== PLAYER_TEAM;
    // 沒在出招時鎖定行留白但佔位，戰報才不會跟著上下跳。
    card.lock.textContent = lockText(f, fighters);
    card.lock.hidden = !enemy || f.phase === "defeated" || f.phase === "";
    setLine(card.strike, enemy ? strikeText(f, fighters) : "");
    card.root.dataset.phase = f.phase;
    card.root.toggleAttribute("data-self", f.id === you);
    if (f.id === you) card.root.setAttribute("aria-current", "true");
    setBar(card.hp, f.hp, f.max_hp);
    setBar(card.sp, f.sp, f.max_sp);
  }
}
