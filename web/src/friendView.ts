// 城鎮的「好友」分頁與組隊邀請。畫面依伺服器回傳的清單重畫。
import { actionButton, byId, make } from "./dom.ts";
import { rememberFocus } from "./focus.ts";
import { addInvitation, changeFriend, type FriendAction, fetchFriends, friendKey, friendText, friendTexts, invitationText, inviteBlock } from "./friends.ts";
import type { Notify } from "./notice.ts";
import type { Friend, FriendList, Invitation, Party } from "./protocol.ts";
import { unreachable } from "./edition.ts";

/** 好友分頁開著時重新讀取的間隔（毫秒），用來更新線上狀態。 */
const REFRESH_MS = 5000;

export interface FriendHost {
  send(type: string, data: object): void;
  notify: Notify;
  party(): Party | null;
  connected(): boolean;
}

export interface FriendPanel {
  /** 重新讀取清單；quiet 時讀取失敗不提示。 */
  refresh(quiet?: boolean): void;
  render(): void;
  invited(invitation: Invitation): void;
  clearInvitations(): void;
  /** 登出時清掉所有內容。 */
  clear(): void;
}

function row(text: string, controls: HTMLElement[], reason = ""): HTMLElement {
  const item = make("li", "");
  item.append(make("span", "", text), ...controls);
  if (reason) item.append(make("small", "card-reason", reason));
  return item;
}

function fill(id: string, rows: HTMLElement[], empty: string): void {
  byId(id).replaceChildren(...(rows.length > 0 ? rows : [make("li", "empty", empty)]));
}

/** 綁定好友畫面的固定操作，只需呼叫一次。 */
export function bindFriends(host: FriendHost): FriendPanel {
  let list: FriendList | null = null;
  let invitations: Invitation[] = [];
  /** 按過一次「刪除」、等待確認的好友。 */
  let removing = "";
  let busy = false;
  /** 只採用最後送出的請求結果，較早的回應不覆蓋新資料。 */
  let latest = 0;
  /** 上次畫出的內容；沒有變化時不重畫，避免定時更新打斷操作。 */
  let drawn = "";

  async function load(request: () => Promise<FriendList>, quiet: boolean, done = ""): Promise<boolean> {
    const id = ++latest;
    try {
      const next = await request();
      if (id !== latest) return true;
      list = next;
      render();
      if (done) host.notify(done, "success");
      return true;
    } catch (error) {
      if (!quiet && id === latest) {
        host.notify(error instanceof Error && !(error instanceof TypeError) ? error.message : unreachable);
      }
      return false;
    }
  }

  async function act(action: FriendAction, name: string, done: string): Promise<boolean> {
    if (busy) return false;
    const restore = rememberFocus();
    busy = true;
    removing = "";
    host.notify("");
    render();
    const ok = await load(() => changeFriend(action, name), false, done);
    busy = false;
    render();
    restore();
    // 被拒絕多半代表清單已過期。
    if (!ok) void load(fetchFriends, true);
    return ok;
  }

  function friendRow(f: Friend): HTMLElement {
    const blocked = inviteBlock(f, host.party(), host.connected());
    const invite = actionButton("邀請組隊", () => host.send("friend.invite", { name: friendKey(f) }), blocked !== "");
    const confirming = removing === friendKey(f);
    const remove = actionButton(
      confirming ? "確定刪除" : "刪除",
      () => {
        if (confirming) {
          void act("remove", friendKey(f), "已刪除好友。");
          return;
        }
        const restore = rememberFocus();
        removing = friendKey(f);
        render();
        restore();
      },
      busy,
    );
    return row(friendText(f), [invite, remove], blocked);
  }

  function renderInvitations(): void {
    const inParty = host.party() !== null;
    byId("invitations").hidden = invitations.length === 0;
    byId("invitation-list").replaceChildren(
      ...invitations.map((i) =>
        row(
          invitationText(i),
          [
            actionButton("加入", () => host.send("party.join", { code: i.code }), inParty || !host.connected()),
            actionButton("忽略", () => {
              invitations = invitations.filter((other) => other !== i);
              render();
            }),
          ],
          inParty ? "先離開目前的隊伍才能加入" : "",
        ),
      ),
    );
  }

  function render(): void {
    const party = host.party();
    const key = JSON.stringify([list, invitations, removing, busy, host.connected(), party?.in_battle, party?.members.length]);
    if (key === drawn) return;
    drawn = key;
    const restore = rememberFocus();
    renderInvitations();
    byId("friend-invite-hint").hidden = party !== null;
    const incoming = list?.incoming ?? [];
    byId("friend-badge").textContent = String(incoming.length);
    byId("friend-badge").hidden = incoming.length === 0;
    byId<HTMLButtonElement>("friend-add").disabled = busy;
    byId("friend-count").textContent = list ? `好友（${list.friends.length}/${list.max_friends}）` : "好友";
    byId("friend-incoming-area").hidden = incoming.length === 0;
    byId("friend-incoming").replaceChildren(
      ...incoming.map((f) =>
        row(friendText(f), [
          actionButton("接受", () => void act("accept", f.name, "已成為好友。"), busy),
          actionButton("拒絕", () => void act("decline", f.name, "已拒絕邀請。"), busy),
        ]),
      ),
    );
    fill("friend-list", (list?.friends ?? []).map(friendRow), list ? friendTexts.empty : "讀取中……");
    const outgoing = list?.outgoing ?? [];
    byId("friend-outgoing-area").hidden = outgoing.length === 0;
    byId("friend-outgoing").replaceChildren(
      ...outgoing.map((f) => row(friendText(f), [actionButton("收回", () => void act("cancel", friendKey(f), friendTexts.canceled), busy)])),
    );
    restore();
  }

  byId<HTMLFormElement>("friend-form").addEventListener("submit", (event) => {
    event.preventDefault();
    const input = byId<HTMLInputElement>("friend-name");
    const name = input.value.trim();
    if (name === "") return;
    void act("request", name, friendTexts.added).then((ok) => {
      if (ok) input.value = "";
    });
  });

  setInterval(() => {
    // offsetParent 是 null 代表分頁或整個城鎮畫面沒有顯示。
    if (!busy && host.connected() && byId("town-friends").offsetParent !== null) void load(fetchFriends, true);
  }, REFRESH_MS);

  return {
    refresh: (quiet = false) => void load(fetchFriends, quiet),
    render,
    invited(invitation) {
      invitations = addInvitation(invitations, invitation);
      render();
    },
    clearInvitations() {
      invitations = [];
      render();
    },
    clear() {
      latest++;
      list = null;
      invitations = [];
      removing = "";
      byId<HTMLInputElement>("friend-name").value = "";
      render();
    },
  };
}
