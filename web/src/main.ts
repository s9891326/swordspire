import "./style.css";
import { currentUser, disconnect, logout, submitCredentials } from "./auth.ts";
import { bindChat, clearChat, receiveChat, showChat } from "./chat.ts";
import { type Attribute, allocate, createCharacter, dismantle, equip, equipmentName, fetchCharacter, setLoadout, setLock, settlementLines, statLines } from "./character.ts";
import { byId, make, reveal } from "./dom.ts";
import { clearFighters, renderFighters } from "./fighters.ts";
import { rememberFocus } from "./focus.ts";
import { bindMenu } from "./menu.ts";
import { bindMoveCard, closeMoveCard } from "./moveView.ts";
import { bindPack } from "./packView.ts";
import { invitedText } from "./friends.ts";
import { bindFriends } from "./friendView.ts";
import { appendLines, clearEarlierStages, clearLines, filterLines, replaceLines, stayAtBottom } from "./log.ts";
import { announcement, createNotifier } from "./notice.ts";
import { isLeader, reasonText } from "./party.ts";
import { bindLocation, renderLocation, selectedFloor } from "./locationView.ts";
import { bindParty, renderParty, renderPartyList, renderStartFilter } from "./partyView.ts";
import { loadFilter, loadGuideOpen, loadRefill, loadStyle, saveFilter, saveGuideOpen, saveRefill, saveStyle } from "./preference.ts";
import type { Catalog, Character, EnhanceOutcome, EnhanceRules, Option as Choice, Party, Quest, Recipes, ServerMessage, Settlement, ShopItem } from "./protocol.ts";
import { bindRest, renderRest } from "./restView.ts";
import { claimQuest, fetchQuests } from "./quests.ts";
import { renderQuests } from "./questView.ts";
import { bindSort, renderSheet } from "./sheet.ts";
import { craft, fetchRecipes, forgedText } from "./craft.ts";
import { renderCraft } from "./craftView.ts";
import { enhance, fetchEnhanceRules, outcomeText } from "./enhance.ts";
import { renderEnhance } from "./enhanceView.ts";
import { buy, fetchShop, RequestIds, sellEquipment, sellItem } from "./shop.ts";
import { renderShop } from "./shopView.ts";
import { battleSound } from "./sound.ts";
import { bindSound } from "./soundView.ts";
import { type Anchor, applyMessage, type Battle, cardFighters, continueDelayMs, DEFAULT_STYLE, monstersText, telegraphs } from "./state.ts";
import { renderTelegraphs, updateCountdowns } from "./telegraph.ts";
import { departLines, EVENT_FLOOR, previewLines, progressName, setTower } from "./tower.ts";
import { departNote } from "./town.ts";
import { bindTownNav } from "./townNav.ts";

const storage = () => window.localStorage;
const unreachable = "無法連到伺服器";

const styleSelect = byId<HTMLSelectElement>("style");
const weaponSelect = byId<HTMLSelectElement>("weapon");
const startButton = byId<HTMLButtonElement>("start");
const eventButton = byId<HTMLButtonElement>("event-start");
const refillSelects = [...document.querySelectorAll<HTMLSelectElement>("[data-refill]")];
const retryButton = byId<HTMLButtonElement>("retry");
const createButton = byId<HTMLButtonElement>("create");
const attributeButtons = [...document.querySelectorAll<HTMLButtonElement>("[data-attribute]")];

let catalog: Catalog | null = null;
let socket: WebSocket | null = null;
let battle: Battle | null = null;
let character: Character | null = null;
/** 目前所在的隊伍；連線中斷就離開隊伍。 */
let party: Party | null = null;
/** 建立角色、分配屬性點或買賣的請求尚未回應。 */
let saving = false;
/** 商店販售的道具；第一次打開商店時才讀取。 */
let stock: ShopItem[] = [];
let recipes: Recipes | null = null;
let enhanceRules: EnhanceRules | null = null;
let quests: Quest[] = [];
const requestIds = new RequestIds();
const sound = bindSound(storage);
/** 已送出 battle.start、還沒收到回應。 */
let starting = false;
let seq = 0;
let anchor: Anchor = { tick: 0, at: 0 };

function connected(): boolean {
  return socket?.readyState === WebSocket.OPEN;
}

function send(type: string, data: object): void {
  // 下一個操作開始時收掉前一則訊息。
  notify("");
  socket?.send(JSON.stringify({ type, seq: ++seq, data }));
}

const notify = createNotifier((next) => {
  const { text, kind, canRetry } = next;
  const spoken = announcement(next);
  byId("announce-status").textContent = spoken.status;
  byId("announce-alert").textContent = spoken.alert;
  const panel = byId("notice");
  byId("notice-text").textContent = text;
  panel.dataset.kind = kind;
  panel.hidden = text === "";
  retryButton.hidden = !canRetry;
  // 需要重新連線時不能關掉，否則按鈕跟著消失。
  byId("notice-close").hidden = canRetry;
});

const friends = bindFriends({ send, notify, party: () => party, connected });

function fill(select: HTMLSelectElement, choices: Choice[]): void {
  select.replaceChildren(...choices.map((c) => new Option(c.name, c.id)));
}

function updateControls(): void {
  // 組隊中由隊長出發。
  startButton.disabled = !connected() || starting || saving || party !== null;
  eventButton.disabled = startButton.disabled;
  byId("depart-note").textContent = departNote(connected(), party !== null);
  weaponSelect.disabled = !catalog;
  createButton.disabled = !catalog || saving;
  for (const b of attributeButtons) b.disabled = saving || starting || !character?.unspent_points;
  // 開戰回應前不能換風格，避免第一個快照與選擇不一致。
  styleSelect.disabled = !catalog || starting;
  for (const select of refillSelects) select.disabled = !catalog || starting;
  renderParty(party, connected(), send);
  showChat(party !== null, connected());
  friends.render();
  renderDepart();
  if (battle) renderRestPoint(battle);
}

/** 出發畫面的進度與下一關資訊；單人從選好的起始關出發，組隊依隊伍的起始關。 */
function renderDepart(): void {
  if (!catalog) return;
  renderLocation(catalog, character);
  const lines = (floor: number) => departLines(catalog?.start_stages ?? [], floor, character?.new_layer_stage ?? 0, catalog?.event);
  byId("depart-stage").replaceChildren(...lines(selectedFloor()).map((line) => make("li", "", line)));
  byId("party-stage").replaceChildren(...lines(party?.floor ?? selectedFloor()).map((line) => make("li", "", line)));
  // 活動期間外不顯示入口；是否開放仍由伺服器判斷。
  byId("event-entry").hidden = !catalog.event;
  const event = catalog.event ? previewLines("挑戰目標", catalog.event) : [];
  byId("event-info").replaceChildren(...event.map((line) => make("li", "", line)));
}

function show(screen: "auth" | "lobby" | "battle"): void {
  if (screen !== "battle") closeMoveCard();
  // 換畫面時回到頁首，不沿用上一個畫面的捲動位置。
  if (byId(screen).hidden) window.scrollTo(0, 0);
  byId("auth").hidden = screen !== "auth";
  byId("lobby").hidden = screen !== "lobby";
  byId("battle").hidden = screen !== "battle";
}

/** 有角色後才需要選戰報風格；登入與建立角色畫面不顯示。 */
function showStyleChoice(): void {
  byId("style-label").hidden = character === null;
}

function showResult(text: string, settlement?: Settlement, stats: string[] = []): void {
  const panel = byId("result");
  const appeared = Boolean(panel.hidden);
  panel.hidden = text === "";
  byId("result-text").textContent = text;
  const lines = settlement ? settlementLines(settlement) : [];
  byId("settlement").replaceChildren(...lines.map((line) => make("li", "", line)));
  byId("stats-title").hidden = stats.length === 0;
  byId("stats").replaceChildren(...stats.map((line) => make("li", "", line)));
  reveal(panel, appeared);
}

/** 顯示大廳的角色狀態；還沒有角色時顯示建立表單。 */
function showCharacter(next: Character | null): void {
  character = next;
  byId("create-form").hidden = next !== null;
  byId("sheet").hidden = next === null;
  showStyleChoice();
  if (next) {
    renderSheet(next, {
      equip: (id, slot) => void save(() => equip(id, slot), "裝備已更換。"),
      loadout: (skills) => void save(() => setLoadout(skills), "劍技欄已更新。"),
      dismantle: (equipmentId) => void trade(`dismantle:${equipmentId}`, (id) => dismantle(equipmentId, id), "分解完成。"),
      lock: (target, locked) => void save(() => setLock(target, locked), locked ? "已鎖定。" : "已解鎖。"),
    });
  }
  renderTown();
  updateControls();
  // 角色一有變化，任務進度就可能跟著變。
  if (next) void loadQuests();
  else quests = [];
}

/** 重畫商店與製作頁；商品與配方還沒讀到時畫空的。 */
function renderTown(): void {
  if (!character) return;
  // 請求進行中按鈕暫時停用，焦點等 save 結束再放回。
  const restore = saving ? () => {} : rememberFocus();
  renderQuests(quests, saving, (questId) => void save(() => claimQuest(questId), "已領取獎勵。"));
  renderCraft(recipes, character, saving, (recipeId, name) => void forgeOrCraft(recipeId, name));
  renderEnhance(enhanceRules, character, saving, (equipmentId, direction, boosters) => void upgrade(equipmentId, direction, boosters));
  renderShop(stock, character, saving, {
    buy: (itemId, quantity) => void trade(`buy:${itemId}:${quantity}`, (id) => buy(itemId, quantity, id), "購買完成。"),
    sell: (key, quantity, equipmentId) => {
      const request =
        equipmentId === undefined
          ? (id: string) => sellItem(key, quantity, id)
          : (id: string) => sellEquipment(equipmentId, id);
      void trade(`sell:${key}:${quantity}`, request, "已賣出。");
    },
  });
  restore();
}

async function loadStock(): Promise<void> {
  if (stock.length > 0) return;
  try {
    stock = await fetchShop();
    renderTown();
  } catch {
    notify("無法讀取商店商品。");
  }
}

async function loadRecipes(): Promise<void> {
  try {
    recipes = await fetchRecipes();
    renderTown();
  } catch {
    notify("無法讀取製作配方。");
  }
}

async function loadQuests(): Promise<void> {
  try {
    quests = await fetchQuests();
    renderTown();
  } catch {
    notify("無法讀取任務。");
  }
}

async function loadEnhance(): Promise<void> {
  try {
    enhanceRules = await fetchEnhanceRules();
    renderTown();
  } catch {
    notify("無法讀取強化規則。");
  }
}

/** 製作或鑄造；鑄造的結果以訊息列出能力值。 */
async function forgeOrCraft(recipeId: string, name: string): Promise<void> {
  let done = "";
  let sword = false;
  await trade(`craft:${recipeId}:${name}`, async (id) => {
    const next = await craft(recipeId, id, name);
    const forged = next.equipment.find((e) => e.id === next.forged_id);
    sword = forged !== undefined;
    done = forged ? forgedText(forged) : "製作完成。";
    return next;
  });
  if (done) notify(done, "success");
  if (sword) sound.play(styleSelect.value, "forge");
  await loadRecipes();
}

/** 強化武器；結果以訊息顯示，之後重讀規則以更新輔助素材的持有量。 */
async function upgrade(equipmentId: number, direction: string, boosters: number): Promise<void> {
  const target = character?.equipment.find((e) => e.id === equipmentId);
  const name = target ? equipmentName(target) : "武器";
  let outcome: EnhanceOutcome | undefined;
  await trade(`enhance:${equipmentId}:${direction}:${boosters}`, async (id) => {
    const next = await enhance(equipmentId, direction, boosters, id);
    outcome = next.result;
    return next;
  });
  if (outcome) {
    notify(outcomeText(name, outcome), outcome.success ? "success" : "error");
    sound.play(styleSelect.value, outcome.success ? "enhanced" : "enhance_failed");
  }
  await loadEnhance();
}

/** 買賣與製作：連線中斷時重試沿用同一個請求編號，伺服器才不會重複扣款。 */
async function trade(key: string, request: (requestId: string) => Promise<Character>, done = ""): Promise<void> {
  const reached = await save(() => request(requestIds.next(key)), done);
  if (reached) requestIds.settled();
}

async function refreshCharacter(): Promise<void> {
  try {
    showCharacter(await fetchCharacter());
  } catch {
    notify("無法讀取角色資料。", "error", true);
  }
}

/** 執行一個會改變角色的請求，成功時顯示 done；回傳是否收到伺服器的明確回應（成功或拒絕）。 */
async function save(request: () => Promise<Character>, done = ""): Promise<boolean> {
  if (saving) return false;
  const restore = rememberFocus();
  saving = true;
  notify("");
  updateControls();
  let reached = true;
  try {
    showCharacter(await request());
    notify(done, "success");
  } catch (error) {
    const known = error instanceof Error && !(error instanceof TypeError) && error.message !== unreachable;
    reached = known;
    notify(known ? (error as Error).message : unreachable);
  }
  saving = false;
  renderTown();
  updateControls();
  restore();
  return reached;
}

function renderBattle(current: Battle): void {
  byId("floor").textContent = progressName(current.floor);
  byId("stage-monsters").textContent = monstersText(current.fighters);
  renderFighters(cardFighters(current), current.you);
  renderTelegraphs(telegraphs(current));
  tickCountdowns();
  renderRestPoint(current);
  const won = current.floor === EVENT_FLOOR ? "討伐成功！HP / SP 已回滿" : "平安回城！HP / SP 已回滿";
  const result = current.victory ? won : "全滅……回城後 HP / SP 回滿";
  showResult(current.ended ? result : "", current.settlement, statLines(current.stats ?? [], current.you));
}

/** 整備點的畫面；繼續鈕在停留時間夠了之後才能按。 */
function renderRestPoint(current: Battle): void {
  renderRest({
    rest: current.rest,
    me: current.fighters.find((f) => f.id === current.you),
    leader: party === null || isLeader(party),
    connected: connected(),
    delayMs: current.rest && catalog ? continueDelayMs(current.rest, anchor, performance.now(), catalog.tick_ms) : 0,
    advanceStages: catalog?.advance_stages ?? 0,
  });
}

function tickCountdowns(): void {
  if (catalog) updateCountdowns(anchor, performance.now(), catalog.tick_ms);
  if (battle?.rest) renderRestPoint(battle);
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
    if (message.data.party?.code !== party?.code) clearChat();
    party = message.data.party;
    // 加入任何隊伍後，手上的組隊邀請作廢。
    if (party) friends.clearInvitations();
    // 離開隊伍後舊的公開列表可能已過期。
    if (party) byId("party-list").replaceChildren();
    notify(reasonText(message.data));
    updateControls();
    restore();
    return;
  }
  if (message.type === "party.list") {
    renderPartyList(message.data.parties, send);
    return;
  }
  const started = starting;
  // 重新連線接回戰鬥時，伺服器直接送快照。
  const resumed = battle === null;
  const cue = battleSound(battle, message);
  battle = applyMessage(battle, message);
  if (!battle) return;
  if (cue) sound.play(styleSelect.value, cue);
  anchor = { tick: battle.tick, at: performance.now() };
  if (message.type === "run.intermission") {
    const current = battle;
    stayAtBottom(() => renderBattle(current));
    return;
  }
  if (message.type === "battle.events") {
    const current = battle;
    stayAtBottom(() => {
      renderBattle(current);
      appendLines(message.data.lines);
    });
    return;
  }
  starting = false;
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

function showUser(name: string): void {
  byId("username").textContent = name;
  byId("settings").hidden = name === "";
  if (name === "") byId<HTMLDetailsElement>("settings").open = false;
}

/** 放棄目前的連線與戰鬥，回到登入畫面。 */
function showLogin(): void {
  const old = socket;
  socket = null;
  old?.close();
  sound.stop();
  battle = null;
  party = null;
  clearChat();
  friends.clear();
  byId("party-list").replaceChildren();
  showCharacter(null);
  byId<HTMLInputElement>("create-name").value = "";
  starting = false;
  renderTelegraphs([]);
  showUser("");
  notify("");
  show("auth");
  updateControls();
}

function connect(): void {
  const scheme = location.protocol === "https:" ? "wss:" : "ws:";
  const ws = new WebSocket(`${scheme}//${location.host}/ws`);
  socket = ws;
  seq = 0;
  ws.addEventListener("open", () => {
    notify("");
    // 伺服器只記在記憶體，每次連線都送一次偏好。
    sendRefill();
    // 有待回覆的好友邀請時，分頁按鈕要標示。
    if (character) friends.refresh(true);
    updateControls();
  });
  ws.addEventListener("message", (event) => {
    if (socket === ws) receive(JSON.parse(String(event.data)) as ServerMessage);
  });
  ws.addEventListener("close", (event) => {
    // 主動放棄的連線不用處理。
    if (socket !== ws) return;
    const lost = battle !== null && !battle.ended;
    const result = disconnect(event.code, lost);
    if (result.login) {
      showLogin();
      return;
    }
    battle = null;
    party = null;
    clearChat();
    friends.clearInvitations();
    byId("party-list").replaceChildren();
    starting = false;
    renderTelegraphs([]);
    if (lost) showResult("戰鬥連線中斷");
    notify(result.notice, "error", true);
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
  const choices = [{ id: "0", name: "關閉" }, ...loaded.refill_percents.map((p) => ({ id: String(p), name: `HP 低於 ${p}%` }))];
  for (const select of refillSelects) fill(select, choices);
  showRefill(loadRefill(storage, loaded.refill_percents));
  return loaded;
}

/** 讓每個畫面上的自動補給選單一致。 */
function showRefill(percent: number): void {
  for (const select of refillSelects) select.value = String(percent);
}

function sendRefill(): void {
  if (catalog && connected()) send("run.refill", { percent: loadRefill(storage, catalog.refill_percents) });
}

/** 活動可能在畫面開著的期間開始或結束，回到城鎮與打開出發分頁時重新讀取。 */
async function refreshEvent(): Promise<void> {
  if (!catalog) return;
  try {
    catalog.event = (await loadCatalog()).event;
    updateControls();
  } catch {
    // 讀不到時沿用原本的入口；挑戰仍由伺服器判斷。
  }
}

async function boot(): Promise<void> {
  // 避免重複按下時建立多條連線。
  retryButton.disabled = true;
  notify("");
  try {
    catalog ??= await loadCatalog();
    setTower(catalog.tower);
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
  } catch {
    notify("無法連到伺服器。", "error", true);
  }
  retryButton.disabled = false;
  updateControls();
}

async function authenticate(action: "register" | "login"): Promise<void> {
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
    notify(error instanceof Error && !(error instanceof TypeError) ? error.message : "無法連到伺服器");
  }
  for (const b of buttons) b.disabled = false;
}

byId<HTMLFormElement>("auth-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const action = (event.submitter as HTMLButtonElement | null)?.value === "register" ? "register" : "login";
  void authenticate(action);
});

byId("logout").addEventListener("click", () => {
  logout().then(showLogin, () => notify("登出失敗，請再試一次。"));
});

byId<HTMLFormElement>("start-form").addEventListener("submit", (event) => {
  event.preventDefault();
  if (!connected() || starting) return;
  starting = true;
  notify("");
  updateControls();
  send("battle.start", { style: styleSelect.value, floor: selectedFloor() });
});

styleSelect.addEventListener("change", () => {
  saveStyle(storage, styleSelect.value);
  if (battle && connected()) send("report.style", { style: styleSelect.value });
});

for (const select of refillSelects) {
  select.addEventListener("change", () => {
    const percent = Number(select.value);
    saveRefill(storage, percent);
    showRefill(percent);
    // 瀏覽器無法儲存偏好時，仍把這次的選擇送給伺服器。
    if (connected()) send("run.refill", { percent });
  });
}

eventButton.addEventListener("click", () => {
  if (!connected() || starting) return;
  starting = true;
  notify("");
  updateControls();
  send("battle.start", { style: styleSelect.value, event: true });
});

byId<HTMLFormElement>("create-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const name = byId<HTMLInputElement>("create-name").value;
  void save(() => createCharacter(name, weaponSelect.value), "角色建立完成。");
});

for (const button of attributeButtons) {
  button.addEventListener("click", () => {
    const attribute = button.dataset.attribute as Attribute;
    void save(() => allocate({ [attribute]: 1 }), "屬性點已分配。");
  });
}

byId("again").addEventListener("click", () => {
  show("lobby");
  void refreshCharacter();
  void refreshEvent();
});
retryButton.addEventListener("click", () => void boot());
byId("notice-close").addEventListener("click", () => notify(""));
bindTownNav((tab) => {
  if (tab === "depart") void refreshEvent();
  if (tab === "shop") void loadStock();
  if (tab === "forge") {
    void loadRecipes();
    void loadEnhance();
  }
  if (tab === "quests") void loadQuests();
  if (tab === "friends") friends.refresh();
});
const guide = byId<HTMLDetailsElement>("guide");
guide.open = loadGuideOpen(storage);
guide.addEventListener("toggle", () => saveGuideOpen(storage, guide.open));
for (const button of document.querySelectorAll<HTMLButtonElement>("[data-log-filter]")) {
  button.addEventListener("click", () => {
    const filter = button.dataset.logFilter === "key" ? "key" : "all";
    saveFilter(storage, filter);
    filterLines(filter);
  });
}
filterLines(loadFilter(storage));
byId("log-clear").addEventListener("click", clearEarlierStages);
bindParty(send);
bindLocation(() => {
  // 找隊伍時預設查看目前所在層選的起始關。
  const filter = byId<HTMLSelectElement>("party-filter");
  if ([...filter.options].some((o) => o.value === String(selectedFloor()))) filter.value = String(selectedFloor());
  renderDepart();
});
bindSort();
bindRest(send);
bindMenu(byId<HTMLDetailsElement>("settings"));
bindPack();
bindMoveCard();
bindChat(send);

// 倒數的更新頻率與伺服器 tick 相同。
setInterval(tickCountdowns, 100);
void boot();
