"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";

import { listVisibleSkills } from "@/shared/api/skills";
import type { SkillSummaryDTO } from "@/shared/api/skills-types";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";

const SKILL_PAGE_SIZE = 30;

export function useChatSkillCatalog({ enabled, selectedSkills }: { enabled: boolean; selectedSkills: SkillSummaryDTO[] }) {
  const t = useTranslations("chat.composer");
  const [query, setQuery] = React.useState("");
  const [items, setItems] = React.useState<SkillSummaryDTO[]>([]);
  const [nextPage, setNextPage] = React.useState(2);
  const [total, setTotal] = React.useState(0);
  const [loading, setLoading] = React.useState(false);
  const requestVersionRef = React.useRef(0);
  const controllerRef = React.useRef<AbortController | null>(null);
  const selectedItemsRef = React.useRef(selectedSkills);
  selectedItemsRef.current = selectedSkills;

  const requestPage = React.useCallback(async (page: number, append: boolean, requestQuery: string) => {
    const controller = new AbortController();
    controllerRef.current?.abort();
    controllerRef.current = controller;
    const version = ++requestVersionRef.current;
    setLoading(true);
    try {
      const token = await resolveAccessToken();
      if (!token || controller.signal.aborted) return;
      const result = await listVisibleSkills(token, { query: requestQuery.trim(), page, pageSize: SKILL_PAGE_SIZE }, controller.signal);
      if (controller.signal.aborted || version !== requestVersionRef.current) return;
      setItems((current) => {
        const base = append ? current : selectedItemsRef.current;
        return [...base, ...result.results.filter((item) => !base.some((existing) => existing.id === item.id))];
      });
      setTotal(result.total ?? result.results.length);
      setNextPage(page + 1);
    } catch {
      if (!controller.signal.aborted) toast.error(t("knowledgeBaseLoadFailed"));
    } finally {
      if (!controller.signal.aborted && version === requestVersionRef.current) setLoading(false);
    }
  }, [t]);

  React.useEffect(() => {
    if (!enabled) return;
    const timer = window.setTimeout(() => void requestPage(1, false, query), 180);
    return () => {
      window.clearTimeout(timer);
      controllerRef.current?.abort();
    };
  }, [enabled, query, requestPage]);

  React.useEffect(() => () => controllerRef.current?.abort(), []);

  const updateQuery = React.useCallback((value: string) => {
    setItems(selectedItemsRef.current);
    setNextPage(2);
    setTotal(0);
    setQuery(value);
  }, []);

  const loadNextPage = React.useCallback(() => {
    if (loading || items.length >= total) return;
    void requestPage(nextPage, true, query);
  }, [items.length, loading, nextPage, query, requestPage, total]);

  const reset = React.useCallback(() => {
    controllerRef.current?.abort();
    requestVersionRef.current += 1;
    setQuery("");
    setItems([]);
    setNextPage(2);
    setTotal(0);
    setLoading(false);
  }, []);

  return { items, loading, hasMore: items.length < total, query, setQuery: updateQuery, loadNextPage, reset };
}
