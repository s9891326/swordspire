// 大廳：控制項狀態、角色、商店與製作，以及會改變角色的請求。
import { app, attributeButtons, connected, createButton, eventButton, friends, notify, refillSelects, requestIds, send, sound, startButton, styleSelect, weaponPick } from "./app.ts";
import { renderRestPoint } from "./battleScreen.ts";
import { showChat } from "./chat.ts";
import { dismantle, equip, equipmentName, fetchCharacter, setLoadout, setLock } from "./character.ts";
import { byId, make } from "./dom.ts";
import { rememberFocus } from "./focus.ts";
import { closeMoveCard } from "./moveView.ts";
import { renderCraft } from "./craftView.ts";
import { craft, fetchRecipes, forgedText } from "./craft.ts";
import { enhance, fetchEnhanceRules, outcomeText } from "./enhance.ts";
import { renderEnhance } from "./enhanceView.ts";
import { renderLocation, selectedFloor } from "./locationView.ts";
import { renderParty } from "./partyView.ts";
import type { Character, EnhanceOutcome } from "./protocol.ts";
import { fetchAchievements, setTitle } from "./achievements.ts";
import { renderAchievements } from "./achievementView.ts";
import { claimQuest, fetchQuests } from "./quests.ts";
import { renderQuests } from "./questView.ts";
import { renderSheet } from "./sheet.ts";
import { buy, fetchShop, sellEquipment, sellItem } from "./shop.ts";
import { renderShop } from "./shopView.ts";
import { departLines, previewLines } from "./tower.ts";
import { departNote } from "./town.ts";
import { unreachable } from "./edition.ts";

export function updateControls(): void {
  // 組隊中由隊長出發。
  startButton.disabled = !connected() || app.starting || app.saving || app.party !== null;
  eventButton.disabled = startButton.disabled;
  byId("depart-note").textContent = departNote(connected(), app.party !== null);
  weaponPick.disabled = !app.catalog;
  createButton.disabled = !app.catalog || app.saving;
  for (const b of attributeButtons) b.disabled = app.saving || app.starting || !app.character?.unspent_points;
  // 開戰回應前不能換風格，避免第一個快照與選擇不一致。
  styleSelect.disabled = !app.catalog || app.starting;
  for (const select of refillSelects) select.disabled = !app.catalog || app.starting;
  renderParty(app.party, connected(), send);
  showChat(app.party !== null, connected());
  friends.render();
  renderDepart();
  if (app.battle) renderRestPoint(app.battle);
}

/** 出發畫面的進度與下一關資訊；單人從選好的起始關出發，組隊依隊伍的起始關。 */
export function renderDepart(): void {
  const catalog = app.catalog;
  if (!catalog) return;
  renderLocation(catalog, app.character);
  const lines = (floor: number) => departLines(catalog.start_stages ?? [], floor, app.character?.new_layer_stage ?? 0, catalog.event);
  byId("depart-stage").replaceChildren(...lines(selectedFloor()).map((line) => make("li", "", line)));
  byId("party-stage").replaceChildren(...lines(app.party?.floor ?? selectedFloor()).map((line) => make("li", "", line)));
  // 活動期間外不顯示入口；是否開放仍由伺服器判斷。
  byId("event-entry").hidden = !catalog.event;
  const event = catalog.event ? previewLines("挑戰目標", catalog.event) : [];
  byId("event-info").replaceChildren(...event.map((line) => make("li", "", line)));
}

export function show(screen: "auth" | "lobby" | "battle"): void {
  if (screen !== "battle") closeMoveCard();
  // 換畫面時回到頁首，不沿用上一個畫面的捲動位置。
  if (byId(screen).hidden) window.scrollTo(0, 0);
  byId("auth").hidden = screen !== "auth";
  byId("lobby").hidden = screen !== "lobby";
  byId("battle").hidden = screen !== "battle";
}

/** 有角色後才需要選戰報風格；登入與建立角色畫面不顯示。 */
function showStyleChoice(): void {
  byId("style-label").hidden = app.character === null;
}

/** 顯示大廳的角色狀態；還沒有角色時顯示建立表單。 */
export function showCharacter(next: Character | null): void {
  app.character = next;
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
  // 角色一有變化，任務與成就進度就可能跟著變。
  if (next) {
    void loadQuests();
    void loadAchievements();
  } else {
    app.quests = [];
    app.achievements = null;
  }
}

/** 重畫商店與製作頁；商品與配方還沒讀到時畫空的。 */
export function renderTown(): void {
  const character = app.character;
  if (!character) return;
  // 請求進行中按鈕暫時停用，焦點等 save 結束再放回。
  const restore = app.saving ? () => {} : rememberFocus();
  renderQuests(app.quests, app.saving, (questId) => void save(() => claimQuest(questId), "已領取獎勵。"));
  renderAchievements(app.achievements, app.saving, (id) => void save(() => setTitle(id), id ? "已掛上稱號。" : "已取下稱號。"));
  renderCraft(app.recipes, character, app.saving, (recipeId, name) => void forgeOrCraft(recipeId, name));
  renderEnhance(app.enhanceRules, character, app.saving, (equipmentId, direction, boosters) => void upgrade(equipmentId, direction, boosters));
  renderShop(app.stock, character, app.saving, {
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

export async function loadStock(): Promise<void> {
  if (app.stock.length > 0) return;
  try {
    app.stock = await fetchShop();
    renderTown();
  } catch {
    notify("無法讀取商店商品。");
  }
}

export async function loadRecipes(): Promise<void> {
  try {
    app.recipes = await fetchRecipes();
    renderTown();
  } catch {
    notify("無法讀取製作配方。");
  }
}

export async function loadQuests(): Promise<void> {
  try {
    app.quests = await fetchQuests();
    renderTown();
  } catch {
    notify("無法讀取任務。");
  }
}

export async function loadEnhance(): Promise<void> {
  try {
    app.enhanceRules = await fetchEnhanceRules();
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
  const target = app.character?.equipment.find((e) => e.id === equipmentId);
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

export async function refreshCharacter(): Promise<void> {
  try {
    showCharacter(await fetchCharacter());
  } catch {
    notify("無法讀取角色資料。", "error", true);
  }
}

/** 執行一個會改變角色的請求，成功時顯示 done；回傳是否收到伺服器的明確回應（成功或拒絕）。 */
export async function save(request: () => Promise<Character>, done = ""): Promise<boolean> {
  if (app.saving) return false;
  const restore = rememberFocus();
  app.saving = true;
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
  app.saving = false;
  renderTown();
  updateControls();
  restore();
  return reached;
}

export async function loadAchievements(): Promise<void> {
  try {
    app.achievements = await fetchAchievements();
    renderTown();
  } catch {
    notify("無法讀取成就。");
  }
}
