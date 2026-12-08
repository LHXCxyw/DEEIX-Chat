#!/usr/bin/env bash
# 更新部署：重建执行器镜像与应用，并重建 app 容器以刷新启动时固化的镜像 ID。
# 用法：bash deploy/update.sh
# 只涉及 app 与执行器镜像；数据库和缓存的容器不会重建。
set -Eeuo pipefail
cd "$(dirname "$0")/.."

fail() { printf '更新失败：%s\n' "$*" >&2; exit 1; }
command -v docker >/dev/null 2>&1 || fail '未找到 docker CLI'

printf '==> 1/2 构建执行器镜像\n'
docker compose -f docker-compose.agent-build.yml build

printf '==> 2/2 重建并启动应用\n'
docker compose -f docker-compose.yml up -d --build --force-recreate app

docker compose -f docker-compose.yml ps
printf '完成。若 app 日志出现“镜像不可用”，检查 docker images 中两个 deeix-agent 镜像是否存在。\n'
