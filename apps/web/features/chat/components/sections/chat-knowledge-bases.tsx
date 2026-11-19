"use client";

import { BookOpen } from "lucide-react";
import { useTranslations } from "next-intl";
import * as React from "react";
import { toast } from "sonner";

import { Input } from "@/components/ui/input";
import { Spinner } from "@/components/ui/spinner";
import {
  MAX_SELECTED_KNOWLEDGE_BASES,
  useChatKnowledgeBaseCatalog,
} from "@/features/chat/hooks/use-chat-knowledge-base-catalog";
import { ComposerOptionRow } from "@/features/chat/components/shared/composer-option-row";
import { useFeaturePolicy } from "@/shared/hooks/use-feature-policy";

// RAG or embedding switched off is a deliberate admin choice, not a fault: knowledge bases cannot be
// used at all, so the entry is hidden, as when the knowledge-base feature itself is off. Incomplete
// configuration and runtime faults keep the entry and explain why it is unavailable.
const SWITCHED_OFF_REASONS: ReadonlySet<string> = new Set(["rag_disabled", "embedding_disabled"]);

export function ChatKnowledgeBases({
  selectedIDs,
  active = true,
  available,
  unavailableReason,
  onChange,
}: {
  selectedIDs: string[];
  active?: boolean;
  available: boolean | null;
  unavailableReason: string;
  onChange: (ids: string[]) => void;
}) {
  const t = useTranslations("chat.composer");
  const { knowledgeBaseEnabled } = useFeaturePolicy();
  const { open, query, setQuery, items, loading, loadingMore, hasMore, loadMore } =
    useChatKnowledgeBaseCatalog({ selectedIDs, onChange, active });

  React.useEffect(() => {
    if (available === false && selectedIDs.length > 0) onChange([]);
  }, [available, onChange, selectedIDs.length]);

  const selectedSet = React.useMemo(() => new Set(selectedIDs), [selectedIDs]);
  const normalizedQuery = query.trim().toLocaleLowerCase();
  const filteredItems = normalizedQuery
    ? items.filter((item) => `${item.name} ${item.description}`.toLowerCase().includes(normalizedQuery))
    : items;
  let unavailableDescription = t("knowledgeBaseUnavailableDescription");
  switch (unavailableReason) {
    case "embedding_host_missing":
      unavailableDescription = t("knowledgeBaseUnavailableEmbeddingHostMissing");
      break;
    case "embedding_model_missing":
      unavailableDescription = t("knowledgeBaseUnavailableEmbeddingModelMissing");
      break;
    case "embedding_client_missing":
      unavailableDescription = t("knowledgeBaseUnavailableEmbeddingClientMissing");
      break;
    case "vector_store_unavailable":
    case "vector_store_error":
      unavailableDescription = t("knowledgeBaseUnavailableVectorStore");
      break;
  }

  const hidden = !knowledgeBaseEnabled || (available === false && SWITCHED_OFF_REASONS.has(unavailableReason));

  const content = (
      <section
        aria-label={t("knowledgeBases")}
        data-knowledge-bases-popover-content
        className="flex max-h-80 w-full flex-col p-1.5"
      >
        <div className="flex h-7 shrink-0 items-center justify-between gap-3 px-2 text-[11px] font-medium text-foreground/70">
          <span>{t("knowledgeBases")}</span>
          {selectedIDs.length > 0 ? (
            <button
              type="button"
              className="text-[11px] leading-none text-foreground/55 outline-none transition-colors hover:text-foreground focus-visible:text-foreground"
              onClick={() => onChange([])}
            >
              {t("clear")}
            </button>
          ) : null}
        </div>
        {available === false ? (
          <p className="mx-1 mb-1 shrink-0 rounded-md bg-muted/45 px-2.5 py-2 text-[11px] leading-4 text-muted-foreground dark:bg-muted/35">
            {unavailableDescription}
          </p>
        ) : null}
        <div className="mx-1 mb-1 shrink-0">
          <Input
            value={query}
            placeholder={t("searchKnowledgeBases")}
            className="h-7 border-0 bg-muted/45 px-2.5 text-xs shadow-none dark:bg-muted/35"
            disabled={available === false}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => event.stopPropagation()}
          />
        </div>
        <div className="min-h-0 max-h-72 overflow-y-auto px-0.5">
          {loading && items.length === 0 ? (
            <div className="flex items-center justify-center py-6"><Spinner className="size-4" /></div>
          ) : filteredItems.length > 0 ? filteredItems.map((item) => {
            const selected = selectedSet.has(item.publicID);
            const ready = item.readyFileCount > 0;
            return (
              <ComposerOptionRow
                key={item.publicID}
                icon={BookOpen}
                label={<span title={item.name}>{item.name}</span>}
                meta={ready ? t("knowledgeBaseReadyFiles", { count: item.readyFileCount }) : t("knowledgeBaseNotReady")}
                selected={selected}
                disabled={available === false || (!ready && !selected)}
                onClick={() => {
                  if (selected) {
                    onChange(selectedIDs.filter((id) => id !== item.publicID));
                    return;
                  }
                  if (selectedIDs.length >= MAX_SELECTED_KNOWLEDGE_BASES) {
                    toast.error(t("knowledgeBaseLimit", { limit: MAX_SELECTED_KNOWLEDGE_BASES }));
                    return;
                  }
                  onChange([...selectedIDs, item.publicID]);
                }}
              />
            );
          }) : (
            <p className="px-2 py-6 text-center text-xs text-muted-foreground">{t("knowledgeBaseEmpty")}</p>
          )}
          {hasMore ? (
            <button
              type="button"
              className="flex h-7 w-full items-center justify-center rounded-md text-[11px] text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground disabled:pointer-events-none"
              disabled={loadingMore}
              onClick={loadMore}
            >
              {loadingMore ? <Spinner className="size-3" /> : t("knowledgeBaseLoadMore")}
            </button>
          ) : null}
        </div>
      </section>
  );

  return hidden || !open ? null : content;
}
