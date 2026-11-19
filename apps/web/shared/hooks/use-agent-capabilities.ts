"use client";

import * as React from "react";
import { type AgentCapabilities, getAgentCapabilities } from "@/shared/api/agent-capabilities";
import { useAuthSession } from "@/shared/auth/auth-session-context";

export function useAgentCapabilities() {
  const { accessToken } = useAuthSession();
  const [state, setState] = React.useState<{
    token: string | null;
    data: AgentCapabilities | null;
    failed: boolean;
  }>({ token: null, data: null, failed: false });
  const [revision, refresh] = React.useReducer((value: number) => value + 1, 0);

  React.useEffect(() => {
    if (!accessToken) return;
    const controller = new AbortController();
    // 刷新时保留上一次结果，避免面板在重新探测期间闪回"状态未知"
    setState((previous) => ({
      token: accessToken,
      data: previous.token === accessToken ? previous.data : null,
      failed: false,
    }));
    void getAgentCapabilities(accessToken, controller.signal).then(
      (data) => {
        if (!controller.signal.aborted) setState({ token: accessToken, data, failed: false });
      },
      () => {
        if (!controller.signal.aborted) setState({ token: accessToken, data: null, failed: true });
      },
    );
    return () => controller.abort();
  }, [accessToken, revision]);

  // 执行环境探测失败后自动重试：Docker 短暂不可达或探测超时不应让面板长期停在"不可用"
  React.useEffect(() => {
    if (!accessToken || !state.failed || state.token !== accessToken) return;
    const timer = window.setTimeout(refresh, 30_000);
    return () => window.clearTimeout(timer);
  }, [accessToken, refresh, state.failed, state.token]);

  // 回到页面时重新探测，覆盖标签页长时间挂起后容器环境的变化
  React.useEffect(() => {
    if (!accessToken) return;
    const handleVisibility = () => {
      if (document.visibilityState === "visible") refresh();
    };
    document.addEventListener("visibilitychange", handleVisibility);
    return () => document.removeEventListener("visibilitychange", handleVisibility);
  }, [accessToken, refresh]);

  const current = accessToken && state.token === accessToken;
  const data = current ? state.data : null;
  const failed = Boolean(current && state.failed);
  return {
    data,
    failed,
    loading: Boolean(accessToken && !data && !failed),
    refresh,
  };
}
