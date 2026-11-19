"use client";

import { useLocale, useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogHeightTransition,
  DialogTitle,
} from "@/components/ui/dialog";
import { graphModelDisplayName } from "@/features/canvas/model/canvas-graph";
import type { CanvasGenerationMeta } from "@/features/canvas/model/canvas-types";

function MetaField({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1">
      <p className="text-[11px] text-muted-foreground">{label}</p>
      <div className="text-xs break-words text-foreground">{children}</div>
    </div>
  );
}

// 生成参数面板：展示图片素材节点在生成时的提示词、模型与全部参数
export function CanvasGenerationMetaDialog({
  meta,
  open,
  onOpenChange,
}: {
  meta: CanvasGenerationMeta | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useTranslations("canvas.generationMeta");
  const locale = useLocale();
  // 个人模型编码为 personal:<provider>/<model>，展示时只保留上游模型名
  const modelName = meta?.model ? graphModelDisplayName(meta.model) : t("empty");
  const resultCount = meta?.resultCount && meta.resultCount > 0 ? meta.resultCount : 1;
  const params = meta?.options ? Object.entries(meta.options) : [];
  const operationLabel = (() => {
    switch (meta?.operation) {
      case "edit":
        return t("operationEdit");
      case "inpaint":
        return t("operationInpaint");
      case "outpaint":
        return t("operationOutpaint");
      case "crop":
        return t("operationCrop");
      case "generate":
        return t("operationGenerate");
      default:
        return t("empty");
    }
  })();

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent data-canvas-ui="generation-meta" className="gap-0 overflow-hidden p-0 sm:max-w-[560px]">
        <DialogHeightTransition contentClassName="max-h-[min(86vh,760px)]">
          <DialogHeader className="shrink-0 px-5 pb-3 pt-5">
            <DialogTitle>{t("title")}</DialogTitle>
            <DialogDescription>{t("description")}</DialogDescription>
          </DialogHeader>
          <div className="min-h-0 flex-1 space-y-3 overflow-y-auto px-5 py-2">
            <MetaField label={t("prompt")}>
              <pre
                data-canvas-selectable
                className="max-h-48 overflow-auto rounded-lg bg-muted/40 p-2.5 font-mono text-[11px] leading-relaxed whitespace-pre-wrap break-words text-foreground select-text"
              >
                {meta?.prompt?.trim() || t("empty")}
              </pre>
            </MetaField>
            <div className="grid grid-cols-2 gap-3">
              <MetaField label={t("model")}>{modelName}</MetaField>
              <MetaField label={t("operation")}>{operationLabel}</MetaField>
              <MetaField label={t("resultCount")}>{resultCount}</MetaField>
              <MetaField label={t("mediaType")}>
                {meta?.mediaType === "video" ? t("video") : t("image")}
              </MetaField>
              <MetaField label={t("createdAt")}>
                {meta?.createdAt ? new Date(meta.createdAt).toLocaleString(locale) : t("empty")}
              </MetaField>
              <MetaField label={t("source")}>
                <span className="font-mono text-[11px]">{meta?.sourceGenerateID || t("empty")}</span>
              </MetaField>
            </div>
            <div className="space-y-1.5">
              <p className="text-[11px] text-muted-foreground">{t("parameters")}</p>
              {params.length > 0 ? (
                <pre
                  data-canvas-selectable
                  className="max-h-56 overflow-auto rounded-lg border border-border/60 bg-muted/30 p-2.5 font-mono text-[11px] leading-relaxed text-foreground select-text"
                >
                  {JSON.stringify(meta?.options ?? {}, null, 2)}
                </pre>
              ) : (
                <p className="rounded-lg bg-muted/30 px-2.5 py-2 text-[11px] text-muted-foreground">{t("noParameters")}</p>
              )}
            </div>
          </div>
          <DialogFooter className="shrink-0 px-5 py-3">
            <Button onClick={() => onOpenChange(false)}>{t("close")}</Button>
          </DialogFooter>
        </DialogHeightTransition>
      </DialogContent>
    </Dialog>
  );
}
