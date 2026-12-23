// 靜態版的啟動流程：調整頁面、啟動核心，並在爬塔中離開頁面前提醒。
import { app, notify } from "../app.ts";
import { byId } from "../dom.ts";
import { isLeader } from "../party.ts";
import { useTransport } from "../transport.ts";
import { Core, startCore } from "./core.ts";
import { acceptSharedCode, showFriendCode } from "./friendPanel.ts";
import { FriendRooms } from "./friendRooms.ts";
import { relays, rendezvous } from "./link.ts";
import { Network } from "./network.ts";
import { adaptPage } from "./page.ts";
import { bindPartyPanel, showSearching } from "./partyPanel.ts";
import { markLeft, remember, takeResume } from "./resume.ts";
import { bindSave } from "./save.ts";

/** 檢查中繼站是否可用的間隔（毫秒）。 */
const RELAY_CHECK_MS = 2000;

export function startStatic(): void {
  adaptPage();
  const core = new Core(startCore());
  useTransport(core);
  const network = new Network({
    post: (m) => core.peer(m),
    rendezvous,
    openRelays: () => relays().open,
    searching: showSearching,
    remember: (code) => remember(sessionStorage, code),
  });
  core.onpeer = (message) => network.handle(message);
  const friendRooms = new FriendRooms({ post: (m) => core.peer(m), rendezvous });
  core.onfriends = (message) => friendRooms.handle(message);
  bindPartyPanel(network);
  const unfinished = takeResume(sessionStorage, Date.now());
  // 核心可以使用後、頁面開啟即時連線之前送出。
  if (unfinished) core.ready.then(() => core.peer({ type: "peer.resume", code: unfinished }), () => {});
  window.addEventListener("pagehide", () => markLeft(sessionStorage, Date.now()));
  // 啟動失敗的原因由連線流程顯示。
  core.ready.then((version) => (byId("version").textContent = `版本 ${version}`), () => {});
  core.ready.then(
    () => {
      setInterval(() => friendRooms.relays(relays().open), RELAY_CHECK_MS);
      void showFriendCode();
      acceptSharedCode();
      window.addEventListener("hashchange", acceptSharedCode); // 頁面開著時貼上分享連結
    },
    () => {},
  );
  bindSave(core, notify, () => {
    leaving = true;
    location.reload();
  });
  let leaving = false;
  window.addEventListener("beforeunload", (event) => {
    // 進行中的爬塔只存在這個分頁裡；隊長離開時隊伍會解散。
    const hosting = app.party !== null && app.party.members.length > 1 && isLeader(app.party);
    if (!leaving && (hosting || (app.battle && !app.battle.ended))) event.preventDefault();
  });
  // 請瀏覽器在空間不足時保留存檔；被拒絕時照常遊玩。
  void navigator.storage?.persist?.();
}
