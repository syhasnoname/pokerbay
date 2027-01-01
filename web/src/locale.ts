const language = localStorage.getItem("pb-language") || navigator.language
export let english = !language.toLowerCase().startsWith("zh")
export function L(zh: string, en: string) {
  return english ? en : zh
}
export function selectLanguage(en: boolean) {
  english = en
  document.documentElement.lang = L("zh-CN", "en")
  localStorage.setItem("pb-language", document.documentElement.lang)
}
document.documentElement.lang = L("zh-CN", "en")
const errors: Record<string, string> = {
  "邀请无效，请联系房主": "Invalid invitation. Contact the host.",
  "昵称已被使用，请换一个": "Nickname already taken",
  入房密码不正确: "Incorrect password",
  "请填写 1–12 字昵称并选择头像": "Choose a nickname (1–12 characters) and avatar",
  房间已满: "Room full",
  "座位已变化，请重新选择": "Choose another seat",
  房间当前暂停入场: "Room closed for entry",
  牌局已暂停: "Game paused",
  带入超出范围: "Buy-in out of range",
  当前无法补充或金额超出范围: "Rebuy unavailable or out of range",
  "牌桌已更新，请确认后再行动": "Table changed. Review before acting.",
  聊天关闭或消息无效: "Chat disabled or invalid message",
  请稍后再发送: "Please wait before sending again",
  "存储异常，暂时无法确认操作": "Storage error. Waiting for confirmation.",
}
export const explain = (error: string) => (english && error ? (errors[error] ?? "Action unavailable") : error)
