import "./style.css";
import { byId } from "./dom.ts";
import { clearFighters, renderFighters } from "./fighters.ts";
import { appendLines, clearLines, replaceLines } from "./log.ts";
import { loadStyle, saveStyle } from "./preference.ts";
import type { Catalog, Option as Choice, ServerMessage } from "./protocol.ts";
import { type Anchor, applyMessage, type Battle, DEFAULT_STYLE, telegraphs } from "./state.ts";
import { renderTelegraphs, updateCountdowns } from "./telegraph.ts";

const storage = () => window.localStorage;

const styleSelect = byId<HTMLSelectElement>("style");
const weaponSelect = byId<HTMLSelectElement>("weapon");
const startButton = byId<HTMLButtonElement>("start");
const retryButton = byId<HTMLButtonElement>("retry");

let catalog: Catalog | null = null;
let socket: WebSocket | null = null;
let battle: Battle | null = null;
/** 已送出 battle.start、還沒收到回應。 */
let starting = false;
let seq = 0;
let anchor: Anchor = { tick: 0, at: 0 };

function connected(): boolean {
  return socket?.readyState === WebSocket.OPEN;
}

function send(type: string, data: object): void {
  socket?.send(JSON.stringify({ type, seq: ++seq, data }));
}

function notify(text: string, canRetry = false): void {
  byId("notice-text").textContent = text;
  byId("notice").hidden = text === "";
  retryButton.hidden = !canRetry;
}

function fill(select: HTMLSelectElement, choices: Choice[]): void {
  select.replaceChildren(...choices.map((c) => new Option(c.name, c.id)));
}

function updateControls(): void {
  startButton.disabled = !connected() || starting;
  weaponSelect.disabled = !catalog;
  // 開戰回應前不能換風格，避免第一個快照與選擇不一致。
  styleSelect.disabled = !catalog || starting;
}

function show(screen: "lobby" | "battle"): void {
  byId("lobby").hidden = screen !== "lobby";
  byId("battle").hidden = screen !== "battle";
  byId("floor").hidden = screen !== "battle";
}

function showResult(text: string): void {
  byId("result").hidden = text === "";
  byId("result-text").textContent = text;
}

function renderBattle(current: Battle): void {
  byId("floor").textContent = `第 ${current.floor} 層`;
  renderFighters(current.fighters);
  renderTelegraphs(telegraphs(current));
  tickCountdowns();
  showResult(current.ended ? (current.victory ? "勝利！" : "全滅……") : "");
}

function tickCountdowns(): void {
  if (catalog) updateCountdowns(anchor, performance.now(), catalog.tick_ms);
}

function selectStyle(style: string): void {
  styleSelect.value = style;
  saveStyle(storage, style);
}

function receive(message: ServerMessage): void {
  if (message.type === "error") {
    starting = false;
    // 換風格失敗時，選單回到畫面上實際的風格。
    if (battle) selectStyle(battle.style);
    notify(`操作失敗：${message.data.message}`);
    updateControls();
    return;
  }
  const started = starting;
  battle = applyMessage(battle, message);
  if (!battle) return;
  anchor = { tick: battle.tick, at: performance.now() };
  if (message.type === "battle.events") {
    renderBattle(battle);
    appendLines(message.data.lines);
    return;
  }
  starting = false;
  if (started) {
    clearFighters();
    clearLines();
    show("battle");
  }
  renderBattle(battle);
  replaceLines(battle.lines);
  notify("");
  updateControls();
}

function connect(): void {
  const scheme = location.protocol === "https:" ? "wss:" : "ws:";
  const ws = new WebSocket(`${scheme}//${location.host}/ws`);
  socket = ws;
  seq = 0;
  ws.addEventListener("open", () => {
    notify("");
    updateControls();
  });
  ws.addEventListener("message", (event) => {
    receive(JSON.parse(String(event.data)) as ServerMessage);
  });
  ws.addEventListener("close", () => {
    // 伺服器在連線中斷時回收房間，這場戰鬥無法接續。
    const lost = battle !== null && !battle.ended;
    battle = null;
    starting = false;
    renderTelegraphs([]);
    if (lost) showResult("戰鬥中斷");
    notify(lost ? "連線中斷，這場戰鬥已結束。" : "與伺服器的連線中斷。", true);
    updateControls();
  });
}

async function loadCatalog(): Promise<Catalog> {
  const response = await fetch("/api/battle/options");
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  const loaded = (await response.json()) as Catalog;
  fill(weaponSelect, loaded.weapons);
  fill(styleSelect, loaded.styles);
  const saved = loadStyle(storage, DEFAULT_STYLE);
  styleSelect.value = loaded.styles.some((s) => s.id === saved) ? saved : DEFAULT_STYLE;
  return loaded;
}

async function boot(): Promise<void> {
  // 避免重複按下時建立多條連線。
  retryButton.disabled = true;
  notify("");
  try {
    catalog ??= await loadCatalog();
    connect();
  } catch {
    notify("無法連到伺服器。", true);
  }
  retryButton.disabled = false;
  updateControls();
}

byId<HTMLFormElement>("start-form").addEventListener("submit", (event) => {
  event.preventDefault();
  if (!connected() || starting) return;
  starting = true;
  notify("");
  updateControls();
  send("battle.start", { weapon: weaponSelect.value, style: styleSelect.value });
});

styleSelect.addEventListener("change", () => {
  saveStyle(storage, styleSelect.value);
  if (battle && connected()) send("report.style", { style: styleSelect.value });
});

byId("again").addEventListener("click", () => show("lobby"));
retryButton.addEventListener("click", () => void boot());

// 倒數的更新頻率與伺服器 tick 相同。
setInterval(tickCountdowns, 100);
void boot();
