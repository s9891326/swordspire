import "./style.css";
import { app, attributeButtons, connected, eventButton, friends, notify, ranks, refillSelects, retryButton, send, storage, styleSelect, weaponCards } from "./app.ts";
import { logout } from "./auth.ts";
import { tickCountdowns } from "./battleScreen.ts";
import { bindChat } from "./chat.ts";
import { type Attribute, allocate, createCharacter } from "./character.ts";
import { byId } from "./dom.ts";
import { bindMenu } from "./menu.ts";
import { bindMoveCard } from "./moveView.ts";
import { bindPack } from "./packView.ts";
import { clearEarlierStages, filterLines } from "./log.ts";
import { bindLocation, selectedFloor } from "./locationView.ts";
import { bindParty } from "./partyView.ts";
import { loadFilter, saveFilter, saveGuideOpen, saveRefill, saveStyle } from "./preference.ts";
import { bindRest } from "./restView.ts";
import { bindSort } from "./sheet.ts";
import { bindTownNav } from "./townNav.ts";
import { loadEnhance, loadQuests, loadRecipes, loadStock, refreshCharacter, renderDepart, save, show, updateControls } from "./lobby.ts";
import { authenticate, boot, refreshEvent, showLogin, showRefill } from "./session.ts";
import { selectedWeapon } from "./weaponCards.ts";
import { STATIC } from "./edition.ts";
import { useTransport } from "./transport.ts";

if (STATIC) {
  const { Core, startCore } = await import("./static/core.ts");
  useTransport(new Core(startCore()));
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
  if (!connected() || app.starting) return;
  app.starting = true;
  notify("");
  updateControls();
  send("battle.start", { style: styleSelect.value, floor: selectedFloor() });
});

styleSelect.addEventListener("change", () => {
  saveStyle(storage, styleSelect.value);
  if (app.battle && connected()) send("report.style", { style: styleSelect.value });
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
  if (!connected() || app.starting) return;
  app.starting = true;
  notify("");
  updateControls();
  send("battle.start", { style: styleSelect.value, event: true });
});

byId<HTMLFormElement>("create-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const name = byId<HTMLInputElement>("create-name").value;
  void save(() => createCharacter(name, selectedWeapon(weaponCards)), "角色建立完成。");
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
  if (tab === "ranks") ranks.refresh();
});
// 只記玩家手動切換；程式依任務進度設定的預設展開狀態不寫入。
const guide = byId<HTMLDetailsElement>("guide");
byId("guide-toggle").addEventListener("click", () => saveGuideOpen(storage, !guide.open));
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
