#!/usr/bin/env bash
# 首次安装：构建镜像、生成配置、启动常驻服务。
# 用法：bash deploy/install.sh
# 重复执行是安全的：已有配置时跳过初始化，不会覆盖 secret。
set -Eeuo pipefail
cd "$(dirname "$0")/.."

fail() { printf '安装失败：%s\n' "$*" >&2; exit 1; }
command -v docker >/dev/null 2>&1 || fail '未找到 docker CLI'

printf '==> 1/4 构建应用镜像\n'
docker compose -f docker-compose.yml build

printf '==> 2/4 构建执行器镜像\n'
docker compose -f docker-compose.agent-build.yml build

if [[ -f data/agent-deploy/config.yaml ]]; then
  printf '==> 3/4 检测到现有配置，跳过初始化\n'
else
  printf '==> 3/4 生成配置（首次安装）\n'
  docker compose -f docker-compose.yml run --rm config-init
fi

printf '==> 4/4 启动常驻服务\n'
docker compose -f docker-compose.yml up -d

docker compose -f docker-compose.yml ps
printf '完成。首次管理员密码见：docker compose -f docker-compose.yml logs app | grep bootstrap\n'
