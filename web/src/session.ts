// 連線與登入：WebSocket 訊息、開機流程與偏好。
import { app, connected, friends, notify, ranks, refillSelects, retryButton, send, sound, storage, styleSelect, weaponCards } from "./app.ts";
import { renderBattle, showResult } from "./battleScreen.ts";
import { currentUser, disconnect, submitCredentials } from "./auth.ts";
import { clearChat, receiveChat } from "./chat.ts";
import { fetchCharacter } from "./character.ts";
import { byId } from "./dom.ts";
import { clearFighters, showEffects } from "./fighters.ts";
import { rememberFocus } from "./focus.ts";
import { invitedText } from "./friends.ts";
import { loadStyle, loadRefill } from "./preference.ts";
import { appendLines, clearLines, replaceLines, stayAtBottom } from "./log.ts";
import { hostGone, reasonText } from "./party.ts";
import { renderPartyList, renderStartFilter } from "./partyView.ts";
import type { Catalog, Option as Choice, ServerMessage } from "./protocol.ts";
import { saveStyle } from "./preference.ts";
import { battleSound } from "./sound.ts";
import { applyMessage, DEFAULT_STYLE } from "./state.ts";
import { renderTelegraphs } from "./telegraph.ts";
import { setTower } from "./tower.ts";
import { renderWeaponCards } from "./weaponCards.ts";
import { show, showCharacter, updateControls } from "./lobby.ts";
import { connectSocket, FatalError, request } from "./transport.ts";
import { unreachable } from "./edition.ts";

function fill(select: HTMLSelectElement, choices: Choice[]): void {
  select.replaceChildren(...choices.map((c) => new Option(c.name, c.id)));
}

function selectStyle(style: string): void {
  styleSelect.value = style;
  saveStyle(storage, style);
}

function receive(message: ServerMessage): void {
  if (message.type === "error") {
    app.starting = false;
    // 換風格失敗時，選單回到畫面上實際的風格。
    if (app.battle) selectStyle(app.battle.style);
    notify(`操作失敗：${message.data.message}`);
    if (message.data.code === "event_closed") void refreshEvent();
    updateControls();
    return;
  }
  if (message.type === "friend.invitation") {
    friends.invited(message.data);
    return;
  }
  if (message.type === "friend.invited") {
    notify(invitedText(message.data.name, message.data.created), "success");
    return;
  }
  if (message.type === "friend.changed") {
    friends.refresh(true);
    return;
  }
  if (message.type === "chat.messages") {
    receiveChat(message.data);
    return;
  }
  if (message.type === "party.state") {
    const restore = rememberFocus();
    // 離開或換隊伍時清掉前一隊的聊天。
    if (message.data.party?.code !== app.party?.code) clearChat();
    app.party = message.data.party;
    // 加入任何隊伍後，手上的組隊邀請作廢。
    if (app.party) friends.clearInvitations();
    // 離開隊伍後舊的公開列表可能已過期。
    if (app.party) byId("party-list").replaceChildren();
    // 靜態版的戰鬥在隊長的瀏覽器執行，隊長離線後這趟無法繼續。
    if (hostGone(message.data) && app.battle && !app.battle.ended) {
      app.battle = null;
      renderTelegraphs([]);
      showResult("戰鬥連線中斷");
    }
    notify(reasonText(message.data));
    updateControls();
    restore();
    return;
  }
  if (message.type === "party.list") {
    renderPartyList(message.data.parties, send);
    return;
  }
  const started = app.starting;
  // 重新連線接回戰鬥時，伺服器直接送快照。
  const resumed = app.battle === null;
  const cue = battleSound(app.battle, message);
  app.battle = applyMessage(app.battle, message);
  const battle = app.battle;
  if (!battle) return;
  if (cue) sound.play(styleSelect.value, cue);
  app.anchor = { tick: battle.tick, at: performance.now() };
  if (message.type === "run.intermission") {
    stayAtBottom(() => renderBattle(battle));
    return;
  }
  if (message.type === "battle.events") {
    stayAtBottom(() => {
      renderBattle(battle);
      appendLines(message.data.lines);
      showEffects(message.data.lines);
    });
    return;
  }
  app.starting = false;
  // 隊伍出發時成員沒有送出請求；房間從 tick 0 開始送快照。
  const entering = started || resumed || message.data.tick === 0;
  // 準備之後才改的風格，出發後補送給伺服器。
  if (entering && message.data.style !== styleSelect.value) {
    send("report.style", { style: styleSelect.value });
  }
  if (entering) {
    clearFighters();
    clearLines();
    show("battle");
  }
  renderBattle(battle);
  replaceLines(battle.lines);
  notify("");
  updateControls();
}

export function showUser(name: string): void {
  byId("username").textContent = name;
  byId("settings").hidden = name === "";
  if (name === "") byId<HTMLDetailsElement>("settings").open = false;
}

/** 放棄目前的連線與戰鬥，回到登入畫面。 */
export function showLogin(): void {
  const old = app.socket;
  app.socket = null;
  old?.close();
  sound.stop();
  app.battle = null;
  app.party = null;
  clearChat();
  friends.clear();
  ranks.clear();
  byId("party-list").replaceChildren();
  showCharacter(null);
  byId<HTMLInputElement>("create-name").value = "";
  app.starting = false;
  renderTelegraphs([]);
  showUser("");
  notify("");
  show("auth");
  updateControls();
}

function connect(): void {
  const socket = connectSocket({
    open: () => {
      notify("");
      // 伺服器只記在記憶體，每次連線都送一次偏好。
      sendRefill();
      // 有待回覆的好友邀請時，分頁按鈕要標示。
      if (app.character) friends.refresh(true);
      updateControls();
    },
    message: (text) => {
      if (app.socket === socket) receive(JSON.parse(text) as ServerMessage);
    },
    close: (code) => {
      // 主動放棄的連線不用處理。
      if (app.socket !== socket) return;
      const lost = app.battle !== null && !app.battle.ended;
      const result = disconnect(code, lost);
      if (result.login) {
        showLogin();
        return;
      }
      app.battle = null;
      app.party = null;
      clearChat();
      friends.clearInvitations();
      byId("party-list").replaceChildren();
      app.starting = false;
      renderTelegraphs([]);
      if (lost) showResult("戰鬥連線中斷");
      notify(result.notice, "error", true);
      updateControls();
    },
  });
  app.socket = socket;
  app.seq = 0;
}

async function loadCatalog(): Promise<Catalog> {
  const response = await request("/api/battle/options");
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  const loaded = (await response.json()) as Catalog;
  renderWeaponCards(weaponCards, loaded.weapons);
  fill(styleSelect, loaded.styles);
  const saved = loadStyle(storage, DEFAULT_STYLE);
  styleSelect.value = loaded.styles.some((s) => s.id === saved) ? saved : DEFAULT_STYLE;
  const choices = [{ id: "0", name: "關閉" }, ...loaded.refill_percents.map((p) => ({ id: String(p), name: `HP 低於 ${p}%` }))];
  for (const select of refillSelects) fill(select, choices);
  showRefill(loadRefill(storage, loaded.refill_percents));
  return loaded;
}

/** 讓每個畫面上的自動補給選單一致。 */
export function showRefill(percent: number): void {
  for (const select of refillSelects) select.value = String(percent);
}

function sendRefill(): void {
  if (app.catalog && connected()) send("run.refill", { percent: loadRefill(storage, app.catalog.refill_percents) });
}

/** 活動可能在畫面開著的期間開始或結束，回到城鎮與打開出發分頁時重新讀取。 */
export async function refreshEvent(): Promise<void> {
  if (!app.catalog) return;
  try {
    app.catalog.event = (await loadCatalog()).event;
    updateControls();
  } catch {
    // 讀不到時沿用原本的入口；挑戰仍由伺服器判斷。
  }
}

export async function boot(): Promise<void> {
  // 避免重複按下時建立多條連線。
  retryButton.disabled = true;
  notify("");
  try {
    app.catalog ??= await loadCatalog();
    setTower(app.catalog.tower);
    renderStartFilter();
    // 瀏覽器讀不到 WebSocket 被拒絕的原因，連線前先確認登入狀態。
    const name = await currentUser();
    if (name === null) {
      showLogin();
    } else {
      showUser(name);
      const current = await fetchCharacter();
      // 重新連線時保留中斷的戰鬥畫面。
      if (byId("battle").hidden) show("lobby");
      showCharacter(current);
      connect();
    }
  } catch (error) {
    // 靜態版的核心無法啟動時，重新連線沒有用，直接說明原因。
    const fatal = error instanceof FatalError;
    notify(fatal ? error.message : `${unreachable}。`, "error", !fatal);
  }
  retryButton.disabled = false;
  updateControls();
}

export async function authenticate(action: "register" | "login"): Promise<void> {
  const form = byId<HTMLFormElement>("auth-form");
  const buttons = [...form.querySelectorAll("button")];
  const password = byId<HTMLInputElement>("auth-password");
  const credentials = { username: byId<HTMLInputElement>("auth-username").value, password: password.value };
  for (const b of buttons) b.disabled = true;
  notify("");
  try {
    if (action === "register") await submitCredentials("register", credentials);
    await submitCredentials("login", credentials);
    password.value = "";
    await boot();
  } catch (error) {
    // fetch 本身失敗時丟出 TypeError，訊息不適合給玩家看。
    notify(error instanceof Error && !(error instanceof TypeError) ? error.message : unreachable);
  }
  for (const b of buttons) b.disabled = false;
}
