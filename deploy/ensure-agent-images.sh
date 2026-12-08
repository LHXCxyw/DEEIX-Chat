#!/usr/bin/env bash
# 宿主侧镜像守卫：执行器镜像缺失，或运行中的 app 固化的镜像 ID 与本地不一致时，
# 自动重建执行器镜像并强制重建 app。适合 cron / systemd timer 周期执行。
# 用法：bash deploy/ensure-agent-images.sh [--dry-run]
# --dry-run 只检查并报告（需要操作时退出码 2），不做任何修改。
set -Eeuo pipefail
cd "$(dirname "$0")/.."

DRY_RUN=false
if [[ "${1:-}" == "--dry-run" ]]; then
  DRY_RUN=true
fi

log() { printf '%s %s\n' "$(date -u +'%Y-%m-%dT%H:%M:%SZ')" "$*"; }
fail() { log "失败：$*"; exit 1; }

command -v docker >/dev/null 2>&1 || fail '未找到 docker CLI'
docker compose version >/dev/null 2>&1 || fail '需要 docker compose 插件'

# 同一时间只允许一个守卫运行，避免与手动更新并发构建。
if command -v flock >/dev/null 2>&1; then
  exec 9>/tmp/deeix-agent-guard.lock
  flock -n 9 || { log '另一个守卫正在运行，跳过'; exit 0; }
fi

COMMAND_IMAGE='deeix-agent-command:local'
BROWSER_IMAGE='deeix-agent-browser:local'

need_build=false
for image in "$COMMAND_IMAGE" "$BROWSER_IMAGE"; do
  if ! docker image inspect "$image" >/dev/null 2>&1; then
    log "缺少镜像：$image"
    need_build=true
  fi
done

app_pinned_image() {
  local key=$1
  docker compose -f docker-compose.yml exec -T app cat /proc/1/environ 2>/dev/null \
    | tr '\0' '\n' | sed -n "s/^${key}=//p"
}

needs_recreate() {
  local expected_command expected_browser pinned_command pinned_browser
  expected_command=$(docker image inspect --format '{{.Id}}' "$COMMAND_IMAGE" 2>/dev/null) || return 0
  expected_browser=$(docker image inspect --format '{{.Id}}' "$BROWSER_IMAGE" 2>/dev/null) || return 0
  pinned_command=$(app_pinned_image AGENT_COMMAND_IMAGE)
  pinned_browser=$(app_pinned_image AGENT_PROJECT_BROWSER_IMAGE)
  [[ "$pinned_command" == "$expected_command" && "$pinned_browser" == "$expected_browser" ]]
}

if $need_build; then
  if $DRY_RUN; then
    log '需要重建执行器镜像（dry-run：未执行）'
    exit 2
  fi
  log '开始重建执行器镜像'
  docker compose -f docker-compose.agent-build.yml build || fail '执行器镜像构建失败'
  for image in "$COMMAND_IMAGE" "$BROWSER_IMAGE"; do
    docker image inspect "$image" >/dev/null 2>&1 || fail "构建后仍缺少镜像：$image"
  done
  log '执行器镜像重建完成'
fi

recreate=false
if ! needs_recreate; then
  recreate=true
fi

if $recreate; then
  if $DRY_RUN; then
    log '需要重建 app 容器以刷新镜像 ID（dry-run：未执行）'
    exit 2
  fi
  log '重建 app 容器以刷新镜像 ID'
  docker compose -f docker-compose.yml up -d --force-recreate app || fail 'app 重建失败'
  log 'app 重建完成'
fi

log '检查完成：镜像与 app 固化 ID 一致'
