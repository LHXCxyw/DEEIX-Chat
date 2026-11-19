// 客户端路由在弱网、资源未就绪或当前页面加载卡住时可能迟迟不提交跳转。
// 点击导航后设置兜底：超时后地址仍未变化，就整页强制跳转到目标地址，
// 避免用户点击后一直停留在原页面。
export function scheduleForcedNavigation(href: string, timeoutMs = 1200): void {
  if (typeof window === "undefined") {
    return;
  }
  const destination = new URL(href, window.location.origin).href;
  const start = window.location.href;
  window.setTimeout(() => {
    // 只在用户没有发生任何跳转时兜底，避免覆盖期间的其他导航
    if (window.location.href === start && window.location.href !== destination) {
      window.location.assign(destination);
    }
  }, timeoutMs);
}
