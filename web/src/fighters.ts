// 參戰者卡片。卡片只建立一次，之後更新內容，血條的過場動畫才不會中斷。
import { byId, make } from "./dom.ts";
import { type Floater, floatersByTarget, isHurt, MAX_FLOATERS, stunText } from "./effects.ts";
import { num } from "./format.ts";
import type { Fighter, Line } from "./protocol.ts";
import { type Anchor, lockText, modeName, partText, percent, PLAYER_TEAM, statusText, strikeText, weaponText } from "./state.ts";

interface Card {
  root: HTMLElement;
  name: HTMLElement;
  level: HTMLElement;
  mode: HTMLElement;
  status: HTMLElement;
  stun: HTMLElement;
  parts: HTMLElement;
  weapon: HTMLElement;
  lock: HTMLElement;
  strike: HTMLElement;
  hp: Bar;
  sp: Bar;
  /** 浮動傷害數字的容器。 */
  fx: HTMLElement;
  fighter: Fighter;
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

function makeCard(f: Fighter): Card {
  const root = make("article", "fighter");
  const head = make("div", "head");
  const level = make("span", "level");
  const name = make("strong", "name");
  const mode = make("span", "mode");
  const status = make("span", "status");
  // 倒數每 tick 變動，不讓螢幕閱讀器反覆朗讀；狀態列已讀出「破綻」。
  const stun = make("span", "stun");
  stun.setAttribute("aria-hidden", "true");
  head.append(level, name, status, stun, mode);
  const parts = make("ul", "parts");
  const hp = makeBar("hp", "HP");
  const sp = makeBar("sp", "SP");
  const weapon = make("p", "weapon");
  const lock = make("p", "lock");
  const strike = make("p", "strike");
  // 數字只是視覺效果，同樣的內容戰報已有文字。
  const fx = make("div", "floaters");
  fx.setAttribute("aria-hidden", "true");
  root.append(fx, head, hp.root, sp.root, weapon, parts, lock, strike);
  return { root, name, level, mode, status, stun, parts, weapon, lock, strike, hp, sp, fx, fighter: f };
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
      card = makeCard(f);
      cards.set(f.id, card);
      byId(f.team === PLAYER_TEAM ? "allies" : "enemies").append(card.root);
    }
    card.fighter = f;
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

/** 更新破綻與暈眩的倒數，與預兆倒數同一個計時。 */
export function updateStuns(anchor: Anchor, now: number, tickMs: number): void {
  for (const card of cards.values()) setLine(card.stun, stunText(card.fighter, anchor, now, tickMs));
}

function addFloater(card: Card, floater: Floater): void {
  const el = make("span", `floater ${floater.kind}`, floater.text);
  el.addEventListener("animationend", () => el.remove());
  card.fx.append(el);
  while (card.fx.childElementCount > MAX_FLOATERS) card.fx.firstElementChild?.remove();
}

/** 新到的戰報在卡片上浮出傷害數字並閃爍；只用於即時送達的事件，重連與重看不呼叫。 */
export function showEffects(lines: Line[]): void {
  for (const [id, floaters] of floatersByTarget(lines)) {
    const card = cards.get(id);
    if (!card) continue;
    for (const f of floaters) addFloater(card, f);
    if (floaters.some(isHurt)) {
      // 移除後重設版面再加回，連續受擊時動畫才會重播。
      card.root.classList.remove("hurt");
      void card.root.offsetWidth;
      card.root.classList.add("hurt");
    }
  }
}
