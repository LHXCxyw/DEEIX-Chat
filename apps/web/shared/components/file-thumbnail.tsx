"use client";

import * as React from "react";

import { cn } from "@/lib/utils";
import { readCachedDirectURLs, requestDirectURLs } from "@/shared/lib/file-direct-url";
import { loadThumbnailURL, readCachedThumbnailURL, resolveSignedThumbnailURL } from "@/shared/lib/file-thumbnail";

type FileThumbnailProps = {
  fileID: string;
  alt: string;
  className?: string;
  // 服务端签发的 thumb 档直连地址；缺省时回退鉴权 fetch。
  signedURL?: string;
};

// 懒加载图片缩略图：进入视口（含预加载边距）才加载。
// 优先对象直链（<img> 由 HTTP/边缘缓存），直链不可用或加载失败时回退鉴权 fetch。
export function FileThumbnail({ fileID, alt, className, signedURL }: FileThumbnailProps) {
  const [objectURL, setObjectURL] = React.useState<string | null>(() => readCachedThumbnailURL(fileID));
  const [directURL, setDirectURL] = React.useState<string | null>(
    () => readCachedDirectURLs(fileID)?.thumbnailURL ?? null,
  );
  // 直链被拒后不再重试，避免"失败→清空→重新取回同一地址"的循环。
  const [directFailed, setDirectFailed] = React.useState(false);
  // 直链结论未知前不启动鉴权取字节，否则会与直链并行把整份原图拉一遍。
  const [directResolved, setDirectResolved] = React.useState(false);
  const [visible, setVisible] = React.useState(
    Boolean(signedURL) || objectURL !== null || directURL !== null,
  );
  const containerRef = React.useRef<HTMLSpanElement | null>(null);

  React.useEffect(() => {
    if (objectURL || directURL || signedURL) {
      return;
    }
    const element = containerRef.current;
    if (!element) {
      return;
    }
    if (typeof IntersectionObserver === "undefined") {
      setVisible(true);
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          setVisible(true);
          observer.disconnect();
        }
      },
      { rootMargin: "256px" },
    );
    observer.observe(element);
    return () => observer.disconnect();
  }, [objectURL, directURL, signedURL]);

  React.useEffect(() => {
    if (!visible || signedURL) {
      return;
    }
    if (directFailed || directURL) {
      setDirectResolved(true);
      return;
    }
    let cancelled = false;
    setDirectResolved(false);
    void requestDirectURLs(fileID)
      .then((urls) => {
        if (cancelled) {
          return;
        }
        if (urls.thumbnailURL) {
          setDirectURL(urls.thumbnailURL);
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
  }, [visible, directURL, directFailed, signedURL, fileID]);

  React.useEffect(() => {
    if (!visible || objectURL || directURL || signedURL || !directResolved) {
      return;
    }
    let cancelled = false;
    void loadThumbnailURL(fileID)
      .then((nextURL) => {
        if (!cancelled) {
          setObjectURL(nextURL);
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [visible, objectURL, directURL, directResolved, signedURL, fileID]);

  const src = signedURL ? resolveSignedThumbnailURL(signedURL) : (directURL ?? objectURL);

  return (
    <span ref={containerRef} aria-hidden="true" className={cn("block overflow-hidden rounded-[inherit]", className)}>
      {src ? (
        <img
          src={src}
          alt={alt}
          className="size-full object-cover"
          onError={() => {
            // 直链过期或被边缘拒绝时回到鉴权通道，避免列表出现破图。
            if (directURL) {
              setDirectURL(null);
              setDirectFailed(true);
            }
          }}
        />
      ) : null}
    </span>
  );
}

// 可出缩略图的文件判断：仅位图类图片；SVG 服务端会改写为 text/plain 无法作为图片渲染
export function canShowFileThumbnail(fileCategory: string, mimeType: string): boolean {
  if (fileCategory !== "image") {
    return false;
  }
  return !mimeType.toLowerCase().includes("svg");
}
