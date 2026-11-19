import * as React from "react";

import {
  loadProtectedMarkdownImageBlobURL,
  resolveMarkdownImageSource,
  resolveProtectedMarkdownImageSource,
} from "@/shared/lib/markdown-image-source";
import { requestDirectURLs } from "@/shared/lib/file-direct-url";

export type ImageDisplaySource = {
  // What an <img> can load: the object direct link, the resolved URL, or a blob URL
  // once a protected file has been fetched with credentials. Empty while that runs.
  displaySrc: string;
  resolvedSrc: string;
  // Set for conversation files, which need the bearer token and so cannot be an <img> src.
  protectedSrc: string | null;
  // The credentialed fetch failed. Plain URLs report failures through the <img> error event.
  fetchFailed: boolean;
};

// 受保护图片路径固定为 /api/v1/files/{fileID}/content，取出文件 ID 以换取对象直链。
function parseProtectedFileID(protectedSrc: string | null): string {
  if (!protectedSrc) {
    return "";
  }
  const match = /^\/api\/v1\/files\/([^/]+)\/content$/.exec(new URL(protectedSrc).pathname);
  return match ? decodeURIComponent(match[1]) : "";
}

/** Resolves an image reference from model output (absolute URL or `/api/v1/...` path) to a loadable src. */
export function useImageDisplaySource(src: string | undefined): ImageDisplaySource {
  const resolvedSrc = React.useMemo(() => (src ? resolveMarkdownImageSource(src) : ""), [src]);
  const protectedSrc = React.useMemo(() => (src ? resolveProtectedMarkdownImageSource(src) : null), [src]);
  const fileID = React.useMemo(() => parseProtectedFileID(protectedSrc), [protectedSrc]);
  const [direct, setDirect] = React.useState<{ source: string; url: string } | null>(null);
  const [directFailedSource, setDirectFailedSource] = React.useState<string | null>(null);
  // 直链解析是否已有结论：结论出来前不发起鉴权取字节，
  // 否则每次展示都会额外打一次 /content，把媒体流量又拉回后端。
  const [directResolved, setDirectResolved] = React.useState(false);
  const [blob, setBlob] = React.useState<{ source: string; url: string } | null>(null);
  const [failedSource, setFailedSource] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (!fileID || !protectedSrc) {
      setDirectResolved(false);
      return undefined;
    }
    let cancelled = false;
    setDirectResolved(false);
    void requestDirectURLs(fileID)
      .then((urls) => {
        if (cancelled) {
          return;
        }
        if (urls.contentURL) {
          setDirect({ source: protectedSrc, url: urls.contentURL });
        }
        setDirectResolved(true);
      })
      .catch(() => {
        if (!cancelled) {
          setDirectResolved(true);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [fileID, protectedSrc]);

  const directURL = direct?.source === protectedSrc ? direct.url : "";
  const directUsable = Boolean(directURL) && directFailedSource !== protectedSrc;

  // 直链是否真的可用由一次预加载判定：签名失配或对象被删时回退鉴权通道，
  // 否则用户会看到破图而没有任何补救。
  React.useEffect(() => {
    if (!directURL) {
      return undefined;
    }
    let cancelled = false;
    const probe = new Image();
    probe.onerror = () => {
      if (!cancelled) {
        setDirectFailedSource(protectedSrc);
      }
    };
    probe.src = directURL;
    return () => {
      cancelled = true;
      probe.onerror = null;
    };
  }, [directURL, protectedSrc]);

  React.useEffect(() => {
    if (!protectedSrc || !directResolved || directUsable) {
      return undefined;
    }
    const controller = new AbortController();
    let blobURL = "";
    void loadProtectedMarkdownImageBlobURL(protectedSrc, controller.signal)
      .then((nextBlobURL) => {
        blobURL = nextBlobURL;
        if (controller.signal.aborted) {
          URL.revokeObjectURL(blobURL);
          return;
        }
        setBlob({ source: protectedSrc, url: blobURL });
      })
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") {
          return;
        }
        setFailedSource(protectedSrc);
      });
    return () => {
      controller.abort();
      if (blobURL) {
        URL.revokeObjectURL(blobURL);
      }
    };
  }, [protectedSrc, directResolved, directUsable]);

  // Results are keyed by the source they belong to, so a changed src never shows the previous image.
  const displaySrc = protectedSrc
    ? directUsable
      ? directURL
      : blob?.source === protectedSrc
        ? blob.url
        : ""
    : resolvedSrc;
  return { displaySrc, resolvedSrc, protectedSrc, fetchFailed: protectedSrc !== null && failedSource === protectedSrc };
}
