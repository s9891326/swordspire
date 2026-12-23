// 帳號 API 與連線中斷原因。session token 在 HttpOnly cookie 裡，程式讀不到。
import { request } from "./transport.ts";
import { unreachable } from "./edition.ts";

/** 伺服器主動中斷 WebSocket 的關閉碼，定義見 internal/gateway。 */
export const CLOSE_GOING_AWAY = 1001;
export const CLOSE_REPLACED = 4001;
export const CLOSE_LOGGED_OUT = 4002;

export interface Credentials {
  username: string;
  password: string;
}

/** 中斷連線後要顯示的內容；login 代表回到登入畫面。 */
export type Disconnect = { login: true } | { login: false; notice: string };

export function disconnect(code: number, inBattle: boolean): Disconnect {
  if (code === CLOSE_LOGGED_OUT) return { login: true };
  // 關閉前爬塔已中止並結算，沒有可以接回的戰鬥。
  if (code === CLOSE_GOING_AWAY) {
    return { login: false, notice: "伺服器關閉，爬塔已中止，先前通過關卡的收穫已帶回。請稍後重新整理。" };
  }
  const reason = code === CLOSE_REPLACED ? "這個帳號已在其他地方連線" : "與伺服器的連線中斷";
  return { login: false, notice: inBattle ? `${reason}，限時內重新連線可回到戰鬥。` : `${reason}。` };
}

/** 目前登入的帳號名稱；尚未登入回傳 null。 */
export async function currentUser(): Promise<string | null> {
  const response = await request("/api/session");
  if (response.status === 401) return null;
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return ((await response.json()) as { username: string }).username;
}

/** 呼叫 register 或 login；伺服器拒絕時丟出可直接顯示的訊息。 */
export async function submitCredentials(action: "register" | "login", credentials: Credentials): Promise<string> {
  const response = await request(`/api/${action}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(credentials),
  });
  // 代理或伺服器故障時內文可能不是 JSON。
  const body = (await response.json().catch(() => ({}))) as { username?: string; message?: string };
  if (!response.ok || !body.username) throw new Error(body.message ?? unreachable);
  return body.username;
}

export async function logout(): Promise<void> {
  const response = await request("/api/logout", { method: "POST" });
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
}
