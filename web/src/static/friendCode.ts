// 好友碼的分享連結（WEB-08）。好友碼放在 # 之後，不會送到網站的伺服器。
const PREFIX = "#friend=";

/** 以目前的網址產生分享連結。 */
export function friendLink(href: string, code: string): string {
  const url = new URL(href);
  return `${url.origin}${url.pathname}${PREFIX}${code}`;
}

/** 取出分享連結中的好友碼；不是分享連結或格式不符時回傳空字串。 */
export function sharedCode(hash: string): string {
  const code = hash.startsWith(PREFIX) ? hash.slice(PREFIX.length).toUpperCase() : "";
  return /^[A-Z2-7]{52}$/.test(code) ? code : "";
}
