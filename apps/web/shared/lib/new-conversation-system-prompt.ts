// 新会话系统提示词草稿：首条消息之前还没有会话实体，先存在本地，
// 创建会话时随创建请求提交，成功后清除，避免影响下一条新会话。
const NEW_CONVERSATION_SYSTEM_PROMPT_KEY = "deeix_new_conversation_system_prompt_v1";
const NEW_CONVERSATION_SYSTEM_PROMPT_MAX_CHARS = 20000;

export function readNewConversationSystemPrompt(): string {
  if (typeof window === "undefined") {
    return "";
  }
  try {
    const raw = window.localStorage.getItem(NEW_CONVERSATION_SYSTEM_PROMPT_KEY);
    return raw ? raw.slice(0, NEW_CONVERSATION_SYSTEM_PROMPT_MAX_CHARS) : "";
  } catch {
    return "";
  }
}

export function writeNewConversationSystemPrompt(value: string): void {
  if (typeof window === "undefined") {
    return;
  }
  try {
    const normalized = value.trim();
    if (!normalized) {
      window.localStorage.removeItem(NEW_CONVERSATION_SYSTEM_PROMPT_KEY);
      return;
    }
    window.localStorage.setItem(NEW_CONVERSATION_SYSTEM_PROMPT_KEY, normalized.slice(0, NEW_CONVERSATION_SYSTEM_PROMPT_MAX_CHARS));
  } catch {
    // 存储失败时静默降级：仅本次创建无法带上提示词
  }
}

export function clearNewConversationSystemPrompt(): void {
  if (typeof window === "undefined") {
    return;
  }
  try {
    window.localStorage.removeItem(NEW_CONVERSATION_SYSTEM_PROMPT_KEY);
  } catch {
    // 清理失败不影响会话创建
  }
}

export { NEW_CONVERSATION_SYSTEM_PROMPT_MAX_CHARS };
