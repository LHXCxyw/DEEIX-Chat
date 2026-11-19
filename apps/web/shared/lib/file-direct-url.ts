import { fetchFileDirectURLs, type FileDirectURLsDTO } from "@/shared/api/file";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";

// 媒体直链解析：后端按文件签发对象存储直链，同一自然日内地址稳定。
// 浏览器只把它交给 <img>/<video>；需要字节的场景仍走鉴权内容接口。

// 单次批量的文件上限，与后端绑定校验一致。
const MAX_BATCH_SIZE = 100;
// 合批窗口：同一帧内登记的文件合并为一次请求，避免列表逐项打接口。
const FLUSH_DELAY_MS = 16;

type DirectURLs = {
  contentURL?: string;
  thumbnailURL?: string;
};

const urlCache = new Map<string, DirectURLs>();
const inflight = new Map<string, Promise<DirectURLs>>();
const pendingWaiters = new Map<string, ((value: DirectURLs) => void)[]>();
let flushTimer: ReturnType<typeof setTimeout> | null = null;

function emptyURLs(): DirectURLs {
  return {};
}

async function flushPending(): Promise<void> {
  flushTimer = null;
  const batchIDs = Array.from(pendingWaiters.keys()).slice(0, MAX_BATCH_SIZE);
  if (batchIDs.length === 0) {
    return;
  }
  const waiters = new Map<string, ((value: DirectURLs) => void)[]>();
  for (const fileID of batchIDs) {
    waiters.set(fileID, pendingWaiters.get(fileID) ?? []);
    pendingWaiters.delete(fileID);
  }
  if (pendingWaiters.size > 0) {
    flushTimer = setTimeout(() => void flushPending(), FLUSH_DELAY_MS);
  }

  let resolved: Record<string, FileDirectURLsDTO> = {};
  try {
    const accessToken = await resolveAccessToken();
    if (accessToken) {
      resolved = await fetchFileDirectURLs(accessToken, batchIDs);
    }
  } catch {
    // 直链换取失败不视为错误：调用方回退鉴权内容接口。
    resolved = {};
  }

  for (const [fileID, resolve] of waiters) {
    const urls = resolved[fileID] ?? emptyURLs();
    // 只缓存成功结果：空结果通常意味着当时后端不可签发（未切到 s3、签发失败），
    // 缓存下来会让这次会话永久回退到鉴权通道，直到刷新页面。
    if (urls.contentURL || urls.thumbnailURL) {
      urlCache.set(fileID, urls);
    }
    for (const waiter of resolve) {
      waiter(urls);
    }
  }
}

// readCachedDirectURLs 同步读取已解析结果，供组件首帧直接展示。
export function readCachedDirectURLs(fileID: string): DirectURLs | null {
  return urlCache.get(fileID) ?? null;
}

// requestDirectURLs 登记文件并等待合批结果；未配置直连时返回空对象。
export function requestDirectURLs(fileID: string): Promise<DirectURLs> {
  const cached = urlCache.get(fileID);
  if (cached) {
    return Promise.resolve(cached);
  }
  const running = inflight.get(fileID);
  if (running) {
    return running;
  }
  const task = new Promise<DirectURLs>((resolve) => {
    const waiters = pendingWaiters.get(fileID) ?? [];
    waiters.push(resolve);
    pendingWaiters.set(fileID, waiters);
    if (flushTimer === null) {
      flushTimer = setTimeout(() => void flushPending(), FLUSH_DELAY_MS);
    }
  }).finally(() => {
    inflight.delete(fileID);
  });
  inflight.set(fileID, task);
  return task;
}

// invalidateDirectURLs 在文件被删除或替换后丢弃缓存地址。
export function invalidateDirectURLs(fileID: string): void {
  urlCache.delete(fileID);
}
