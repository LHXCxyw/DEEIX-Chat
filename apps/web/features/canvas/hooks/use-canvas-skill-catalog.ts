"use client";

import * as React from "react";

import { listVisibleSkills } from "@/shared/api/skills";
import type { SkillSummaryDTO } from "@/shared/api/skills-types";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";

// 提示词优化可加载的技能目录：只在面板打开时拉取一次，失败时静默降级为仅模型优化。
export function useCanvasSkillCatalog(enabled: boolean) {
  const [skills, setSkills] = React.useState<SkillSummaryDTO[]>([]);
  const [loading, setLoading] = React.useState(false);

  React.useEffect(() => {
    if (!enabled) {
      return;
    }
    let cancelled = false;
    const controller = new AbortController();
    void (async () => {
      setLoading(true);
      try {
        const token = await resolveAccessToken();
        if (!token || cancelled) {
          return;
        }
        const page = await listVisibleSkills(token, { page: 1, pageSize: 100 }, controller.signal);
        if (!cancelled) {
          setSkills(page.results);
        }
      } catch {
        // 技能目录不可用时仍可用模型直接优化
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    })();
    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [enabled]);

  return { skills, loading };
}
