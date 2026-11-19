"use client";

import { useRouter } from "next/navigation";
import * as React from "react";

import { useSidebarActions, useSidebarIsMobile } from "@/components/ui/sidebar";
import { useShellConversationNavigation } from "@/features/shell/context/shell-conversation-navigation-context";
import { scheduleForcedNavigation } from "@/shared/lib/force-navigation";

function shouldUseNativeNavigation(event: React.MouseEvent<HTMLAnchorElement>) {
  const target = event.currentTarget.getAttribute("target");
  return event.defaultPrevented ||
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey ||
    Boolean(target && target !== "_self");
}

export function useShellSidebarNavigation() {
  const router = useRouter();
  const isMobile = useSidebarIsMobile();
  const { setOpenMobile } = useSidebarActions();
  const { beginConversationNavigation } = useShellConversationNavigation();

  return React.useCallback((conversationID: string, href: string, event: React.MouseEvent<HTMLAnchorElement>) => {
    if (shouldUseNativeNavigation(event)) {
      return;
    }

    event.preventDefault();
    beginConversationNavigation(conversationID);
    router.push(href);
    // 客户端跳转迟迟未完成时整页强制跳转，避免会话切换卡住
    scheduleForcedNavigation(href);
    if (isMobile) {
      setOpenMobile(false);
    }
  }, [beginConversationNavigation, isMobile, router, setOpenMobile]);
}
