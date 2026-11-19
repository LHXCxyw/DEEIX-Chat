"use client";

import dynamic from "next/dynamic";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import * as React from "react";
import {
  SidebarInset,
  SidebarProvider,
  useSidebarActions,
  useSidebarIsMobile,
  useSidebarMobileOpen,
} from "@/components/ui/sidebar";
import { SidebarConversationsProvider } from "@/entities/conversation";
import { ChatSessionProvider, useChatSession } from "@/features/chat";
import { AppSidebar } from "@/features/shell/components/navigation/app-sidebar";
import { MobileHeader } from "@/features/shell/components/sections/mobile-header";
import { ShellConversationNavigationProvider } from "@/features/shell/context/shell-conversation-navigation-context";
import { MobileHeaderActionProvider } from "@/features/shell/context/mobile-header-action-context";
import { AppearancePreferencesSync } from "@/features/settings";
import { UserLocaleSync } from "@/i18n/user-locale-sync";
import { FeatureGate } from "@/shared/capabilities";
import { scheduleForcedNavigation } from "@/shared/lib/force-navigation";

const AnnouncementDialogHost = dynamic(
  () => import("@/features/announcements").then((mod) => mod.AnnouncementDialogHost),
  { ssr: false },
);

const InitialSecurityGuard = dynamic(
  () => import("@/features/auth").then((mod) => mod.InitialSecurityGuard),
  { ssr: false },
);

function ProjectLayoutShell({
  children,
}: {
  children: React.ReactNode;
}) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const isMobile = useSidebarIsMobile();
  const openMobile = useSidebarMobileOpen();
  const { setOpenMobile } = useSidebarActions();
  const { requestNewConversation } = useChatSession();
  const routeKey = `${pathname}?${searchParams.toString()}`;
  const previousRouteKeyRef = React.useRef(routeKey);

  React.useEffect(() => {
    if (previousRouteKeyRef.current === routeKey) {
      return;
    }

    previousRouteKeyRef.current = routeKey;
    if (isMobile && openMobile) {
      setOpenMobile(false);
    }
  }, [isMobile, openMobile, routeKey, setOpenMobile]);

  const handleCreateConversation = React.useCallback(() => {
    requestNewConversation({ projectID: "" });
    if (pathname === "/chat") {
      window.history.pushState(null, "", "/chat");
      return;
    }
    router.push("/chat");
    // 当前页面加载未完成时路由可能迟迟不提交，超时后整页强制跳转
    scheduleForcedNavigation("/chat");
  }, [pathname, requestNewConversation, router]);

  return (
    <>
      <AppSidebar onCreateConversation={handleCreateConversation} />
      <SidebarInset>
        <MobileHeader onCreateConversation={handleCreateConversation} />
        <div className="flex h-full min-h-0 flex-1 flex-col gap-4 overflow-hidden pb-2 md:p-4 md:pt-0">
          {children}
        </div>
      </SidebarInset>
    </>
  );
}

export function ProjectLayout({
  children,
  defaultSidebarOpen = true,
}: {
  children: React.ReactNode;
  defaultSidebarOpen?: boolean;
}) {
  const tRecent = useTranslations("recent");

  return (
    <>
      <UserLocaleSync />
      <AppearancePreferencesSync />
      <InitialSecurityGuard />
      <FeatureGate feature="announcements">
        <AnnouncementDialogHost />
      </FeatureGate>
      <SidebarProvider className="h-svh overflow-hidden" defaultOpen={defaultSidebarOpen}>
        <ShellConversationNavigationProvider>
          <SidebarConversationsProvider
            bulkPendingTitle={tRecent("dialogs.bulk.pending")}
            newConversationTitle={tRecent("newChat")}
          >
            <ChatSessionProvider>
              <MobileHeaderActionProvider>
                <ProjectLayoutShell>{children}</ProjectLayoutShell>
              </MobileHeaderActionProvider>
            </ChatSessionProvider>
          </SidebarConversationsProvider>
        </ShellConversationNavigationProvider>
      </SidebarProvider>
    </>
  );
}
