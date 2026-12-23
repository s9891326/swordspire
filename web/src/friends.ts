// 好友 API 與顯示規則：不碰 DOM，供單元測試。關係與能否邀請一律由伺服器判定。
import type { Friend, FriendList, Invitation, Party } from "./protocol.ts";
import { destination } from "./tower.ts";
import { request } from "./transport.ts";
import { STATIC, unreachable } from "./edition.ts";

export type FriendAction = "request" | "accept" | "decline" | "cancel" | "remove";

/** 隊伍人數上限，與伺服器相同；只用來停用邀請按鈕。 */
const PARTY_SIZE = 6;

async function read(response: Response): Promise<FriendList> {
  // 代理或伺服器故障時內文可能不是 JSON。
  const body = (await response.json().catch(() => ({}))) as Partial<FriendList> & { message?: string };
  if (!response.ok || !body.friends) throw new Error(body.message ?? unreachable);
  return body as FriendList;
}

export async function fetchFriends(): Promise<FriendList> {
  return read(await request("/api/friends"));
}

/** name 是 friendKey 的結果；新增好友時是玩家輸入的內容。 */
export async function changeFriend(action: FriendAction, name: string): Promise<FriendList> {
  const response = await request(`/api/friends/${action}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ name }),
  });
  return read(response);
}

const statusNames = { offline: "離線", town: "在城鎮", party: "組隊中", run: "爬塔中", unknown: "狀態不明" } as const;

/** 好友清單的說明文字；靜態版以好友碼互加，沒有收到的邀請。 */
export const friendTexts = STATIC
  ? { empty: "還沒有好友，把你的好友碼傳給朋友，並加入對方的好友碼。", added: "已加入，等對方也加入你的好友碼。", canceled: "已移除。" }
  : { empty: "還沒有好友，輸入角色名稱送出邀請。", added: "已送出。", canceled: "已收回邀請。" };

/** 操作時用來指定對象的值。 */
export function friendKey(f: Friend): string {
  return f.code ?? f.name;
}

export function friendText(f: Friend): string {
  const tail = f.code?.slice(-4);
  if (tail && !f.name) return `好友碼末 4 碼 ${tail}・等待對方加入你的好友碼`;
  const text = `${f.name}${tail ? `（${tail}）` : ""}・等級 ${f.level}・${f.weapon}`;
  return f.status ? `${text}（${statusNames[f.status]}）` : text;
}

/** 不能邀請好友加入隊伍的原因；空字串代表可以邀請。 */
export function inviteBlock(f: Friend, party: Party | null, connected: boolean): string {
  if (!connected) return "尚未連線到伺服器";
  if (party?.in_battle) return "隊伍戰鬥中";
  if (party && party.members.length >= PARTY_SIZE) return "隊伍已滿";
  if (f.status === "unknown") return "目前無法得知好友的狀態";
  if (f.status !== "town") return "好友不在城鎮";
  return "";
}

/** 邀請送出後的提示；created 代表這次邀請同時建立了隊伍。 */
export function invitedText(name: string, created = false): string {
  return created ? `已建立私人隊伍並邀請 ${name}。` : `已邀請 ${name}。`;
}

export function invitationText(i: Invitation): string {
  return `${i.name} 邀請你組隊（${destination(i.floor)}）`;
}

/** 加入新的組隊邀請；同一位好友的舊邀請被取代。 */
export function addInvitation(list: Invitation[], next: Invitation): Invitation[] {
  return [...list.filter((i) => i.name !== next.name), next];
}
