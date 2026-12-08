# Agent 执行镜像：作用与运作机制

## 0. 文档范围

> 本文是执行镜像机制与运维参考。当前 Agent 架构目标、实施步骤和进度统一在 [ADR 0011](adr/0011-agent-project-development-loop.md) 维护。

本文说明 `deeix-agent-command:local` 与 `deeix-agent-browser:local` 两个镜像的职责、构建方式、就绪判定、调用链路、资源限制、生命周期和故障处理，并给出单机部署下的镜像清理与恢复方式。

这两个镜像不是常驻服务，而是**执行器镜像**：只有在模型真正调用命令或项目浏览器工具时，才会临时创建一个容器，执行结束立即销毁。空闲时它们没有任何容器，因此在 `docker images` 里看起来像"没用到的镜像"，容易被清理工具误删。

相关实现：

| 关注点 | 代码位置 |
| --- | --- |
| 镜像构建 | `deploy/services/agent-command/Dockerfile`、`deploy/services/agent-browser/Dockerfile` |
| 容器执行适配器 | `backend/internal/infra/agentruntime/docker.go`、`readiness.go`、`project_browser.go`、`browser_seccomp.go` |
| 启动与身份固化 | `deploy/one-click.sh`、`docker-compose.yml` |
| 工具编排 | `backend/internal/application/conversation/service_workspace_command.go`、`service_project_browser.go`、`service_agent_capabilities.go` |
| 并发准入 | `backend/internal/domain/admission/`、`backend/internal/infra/persistence/postgres/agentoperation/admission.go` |

## 1. 两个镜像分别是什么

| 项 | `deeix-agent-command:local` | `deeix-agent-browser:local` |
| --- | --- | --- |
| 构建来源 | `deploy/services/agent-command/Dockerfile`（默认构建目标） | `deploy/services/agent-browser/Dockerfile` 的 `project-browser` 目标 |
| 基础镜像 | `python:3.12-slim-bookworm`（可用 `BASE_IMAGE` 覆盖） | `node:22-bookworm-slim` + Playwright Chromium |
| 入口 | `/usr/local/bin/python3 -I /opt/deeix/runner.py` | `/usr/local/bin/node /app/src/project-browser-cli.js` |
| 运行用户 | `65532:65532` | `65532:65532` |
| 健康检查 | `runner.py --healthcheck` | `project-browser-cli.js --selftest` |
| 关键标签 | `io.deeix.agent.runner=deeix-agent-command`、`runner-version=1.0.0`、`protocol=1` | 同上，另加 `io.deeix.agent.runner=deeix-agent-project-browser`、`io.deeix.agent.sandbox-policy=moby-27.5.1-chromium-userns-v2` |
| 服务的工具 | `workspace_run_command` | `project_browser_run` |
| 典型耗时上限 | 容器 40 秒（runner 内部命令最长 30 秒） | 容器 60 秒 |
| 资源上限 | 1 CPU / 256 MiB / 64 PIDs / 工作区 64 MiB | 2 CPU / 1 GiB / 128 PIDs / 工作区 256 MiB |
| 网络 | `--network=none`，完全断网 | `--network=none`，完全断网；公网浏览未开放 |

两者共同点：只从标准输入接收一份 JSON 请求，只从标准输出返回一份 JSON 结果；不导出文件、不挂载宿主目录、不接收秘密、不保留任何修改。容器销毁即销毁全部临时产物。

## 2. 为什么必须是一次性容器

执行模型的隔离保证全部来自容器创建参数（`docker.go` 的 `createArgs`）：

- `--network=none`：无任何出入网络，无法安装依赖、访问接口或外传数据。
- `--read-only` + `--tmpfs=/workspace`：根文件系统只读，唯一可写目录是每次新建的 tmpfs 工作区，容器回收即消失。
- `--cap-drop=ALL` + `--security-opt=no-new-privileges=true`：无特权能力，不可提权。
- `--user=65532:65532`：非 root 运行。
- `--pids-limit`、`--cpus`、`--memory(--memory-swap 等值)`：按任务限制进程数、CPU 和内存。
- `--ipc=private`、`--ulimit=core=0:0`、`--log-driver=none`、`--restart=no`、`--no-healthcheck`、`--init`：不共享 IPC、不落盘日志、不自动重启、避免僵尸进程。
- 不声明任何 `-v/--mount`：宿主文件系统、Docker socket、凭据都不会进入任务容器。
- 浏览器镜像额外 `--cap-add=SYS_CHROOT` + 专用 seccomp 配置（见第 6 节）。

这些参数是"每次任务一份"的。若改成常驻容器 + `docker exec`，CPU/内存/PID 配额会退化为整个容器共享，超时也无法只杀单次任务的进程组，隔离强度会明显低于现在。因此在方式一中，值守容器只负责"引用镜像"，绝不承接执行。

## 3. 构建与镜像身份固化

### 3.1 构建

```bash
docker compose -f docker-compose.agent-build.yml build
```

`agent-command`、`agent-browser` 只定义在 `docker-compose.agent-build.yml` 中，仅用于产出镜像，不会创建容器；运行文件 `docker-compose.yml` 不包含它们，`docker compose up -d` 默认只启动 `app`、`postgres`、`redis`。镜像带 `io.deeix.agent.keep="true"`，清理时可按标签排除（见第 8 节）。

### 3.2 启动时的身份固化

`app` 容器的入口是 `/opt/deeix/one-click.sh app`。启动时它执行：

1. 校验 `/run/deeix-config/config.yaml` 可信存在；
2. 对 `deeix-agent-command:local`、`deeix-agent-browser:local` 分别执行 `docker image inspect`，读取 `.Id` 并校验 `io.deeix.agent.runner` 标签；
3. 把读到的 `sha256:<64hex>` 注入环境变量后 `exec /app/deeix-chat`。

镜像缺失或元数据不符时，入口**不会退出**：只把对应能力的 `*_ENABLED` 置为 `false` 并打印警告，应用继续启动。此时命令或内网浏览器工具不注册、能力面板显示"不可用"或"未启用"，普通对话不受影响。这样即使执行镜像被清理，服务器重启也不会让 `app` 进入重启循环。

注入的变量：

| 变量 | 内容 |
| --- | --- |
| `AGENT_COMMAND_ENABLED` | `true` |
| `AGENT_COMMAND_IMAGE` / `AGENT_COMMAND_ALLOWED_IMAGES` | 命令镜像的 `sha256:<id>` |
| `AGENT_PROJECT_BROWSER_ENABLED` | `true` |
| `AGENT_PROJECT_BROWSER_IMAGE` / `AGENT_PROJECT_BROWSER_ALLOWED_IMAGES` | 浏览器镜像的 `sha256:<id>` |

后端 `config` 层只接受不可变引用：仓库 digest（`repo@sha256:...`）或本地镜像 ID（`sha256:...`），普通标签会被拒绝；白名单直接来自环境变量，用户和模型都无法传入镜像名。

### 3.3 由此产生的两个重要推论

1. 后端创建容器时使用 `--pull=never`，镜像必须已存在本地。
2. 运行期镜像身份不会刷新。**app 启动后如果有人重新构建了 agent 镜像、或清理掉了本地镜像，app 仍持有旧 ID，就绪检查会持续失败，直到 app 容器被重建。**

## 4. 就绪判定（能力面板的数据来源）

前端面板调用 `GET /api/v1/runtime/agent-capabilities`（`Cache-Control: no-store`），后端现场探测，不缓存。

### 4.1 命令能力（`command`）

按顺序校验，任一失败即不可用：

1. 管理员配置了执行器（否则 `command_not_configured`）；
2. `docker info` 5 秒内成功，且 `OSType=linux`、`MemoryLimit`、`SwapLimit`、`CpuCfsQuota`、`CpuCfsPeriod`、`PidsLimit` 全部为 true、`Warnings` 为空；Docker Engine 29 起移除了部分历史字段，缺失字段按新引擎默认支持处理，只拒绝显式 false 与非空 warnings；
3. `docker image inspect <镜像>` 返回且仅返回一个镜像；
4. `Os=linux`、`Config.User=65532:65532`、未声明 `Volumes`；
5. 标签 `io.deeix.agent.runner=deeix-agent-command`、`runner-version=1.0.0`、`protocol=1`；
6. `Entrypoint` 恒等于 `["/usr/local/bin/python3","-I","/opt/deeix/runner.py"]`；
7. `Healthcheck.Test` 恒等于 `["CMD","/usr/local/bin/python3","-I","/opt/deeix/runner.py","--healthcheck"]`；
8. 镜像身份匹配（本地 ID 精确相等，或仓库 digest 命中 `RepoDigests`）。

### 4.2 内网浏览器能力（`project_browser`）

在命令能力的基础上，额外要求：文件存储可用、上传服务可用、`docker image inspect` 满足浏览器镜像契约（`runner=deeix-agent-project-browser`、`sandbox-policy=moby-27.5.1-chromium-userns-v2`、`Entrypoint` 为 node 脚本、健康检查为 `--selftest`、无 `Volumes`、用户 `65532:65532`）。

注意：就绪检查只验证 daemon 与镜像元数据，不会真的启动 Chromium；真实的浏览器沙箱自检发生在每次执行时。

### 4.3 面板映射

| 面板文案 | 对应字段 | 说明 |
| --- | --- | --- |
| 内网浏览器：就绪 / 不可用 | `project_browser.ready` | 取决于 4.2 |
| 命令：就绪 / 不可用 | `command.ready` | 取决于 4.1 |
| 公网浏览器：未开放 | `browser.ready` | 设计上恒为 false，与这两个镜像无关 |

前端在页面加载、标签页重新可见时探测；仅当请求本身失败才每 30 秒自动重试，`ready=false` 不会自动重探，需要刷新或切换页面才重新探测。

## 5. 命令镜像的完整运作链路

以模型调用 `workspace_run_command` 为例：

1. **工具注册**：仅当本轮授权了"运行代码"且命令执行器已配置时，工具才会出现在本轮工具列表中。
2. **构造快照**（`commandSnapshot`）：只收集工作区中的文本类文件（`.txt/.md/.go/.py/.js/.ts/.json/.yaml/.css/.html/.sh/.sql/.lock` 等，以及 `Dockerfile`、`Makefile`），最多 256 个文件、单文件 ≤ 1 MiB、合计 ≤ 2 MiB，逐个校验 SHA-256 并生成快照清单哈希。
3. **操作与审批**：生成幂等 `operation_id`，写入操作记录并审批（有效期 3 分钟，覆盖"排队 + 执行"）。同一操作重复调用会被拒绝，不会重复执行。
4. **执行槽位**：全局 2 个槽位、每用户 1 个；繁忙时最多等待 90 秒，期间顺带回收"已过期且从未绑定容器"的残留租约。
5. **创建容器**：容器名 `deeix-agent-<32hex>`，附管理标签（`managed/owner/task/operation`），参数见第 2 节；创建完成后把不可变容器 ID 绑定到租约，后续回收必须核对身份。
6. **执行**：`docker start --attach --interactive`，请求 JSON 经 stdin 传入；输出受 1 MiB 上限约束，超限即终止。
7. **runner 协议**（`runner.py`）：
   - 请求：`{protocol:1, files:[{path,content,sha256}], argv:[...], timeout_seconds, snapshot_hash, exports?}`；
   - 校验路径（拒绝绝对路径、`..`、反斜杠、冒号、空字节、重复项）、逐文件比对 SHA-256、限制 argv 长度与参数个数；
   - `exports` 为可选的导出声明（≤16 条，相对路径、去重、禁止目录与子路径重叠）；命令结束后收集声明的普通文件（≤128 个、单文件 ≤8 MiB、合计 ≤64 MiB，拒绝符号链接），只返回清单；
   - 以新会话启动子进程，超时（1—30 秒）或输出超限时 `killpg(SIGKILL)` 清理整个进程组；
   - 响应：`{protocol:1, exit_code, stdout, stderr, timeout, output_limit, snapshot_hash, persistent_changes, exports:[{path,size,sha256}], export_error}`。
8. **结果校验**：退出码为 0、JSON 可解析、`protocol=1`、`snapshot_hash` 与本地一致、`persistent_changes=false`，任一不满足按失败或不确定处理。
9. **显式导出**（可选）：命令成功结束后，适配器在容器销毁前用 `docker cp --follow-link=false` 复制声明的路径到临时目录，宿主侧重新校验普通文件、大小上限与 SHA-256，并与 runner 清单逐项比对；全部通过后提交为固定版本产物（绑定输入快照哈希）。命令非零退出、超时、输出超限或任一校验失败都不产生产物。
10. **状态落库**：`succeeded` / `failed`（命令非零退出、超时、输出超限）/ `uncertain`（执行异常，含清理失败）；结果摘要附带 `export` 状态与产物 ID。
11. **清理**：`docker stop --time=0` 后 `docker rm --force --volumes`；容器已被外部回收（如 `docker system prune`）也视为清理成功。清理失败则记录为孤儿并保留租约。

返回给模型的内容只有真实退出码、stdout/stderr（有界）、快照哈希、`persistent_changes=false`，以及成功提交时的产物 ID 与文件清单。

## 6. 浏览器镜像的完整运作链路

1. **工具注册**：需同时满足"本轮授权运行代码"、浏览器运行时已配置、文件存储与上传可用。
2. **参数校验**（`parseBrowserArguments`）：入口必须是无查询参数的 `.html` 路径；动作最多 24 个，只允许 `click` / `fill` / `press`（按键白名单）/ `wait` / `screenshot` / `dom`；不接受 `evaluate`、CDP、任意 JS。
3. **构造快照**：只纳入网页资源扩展名（`.html/.css/.js/.mjs/.json/.png/.jpg/.gif/.webp/.svg/.ico/.woff/.woff2`），最多 64 个文件、单文件 ≤ 1 MiB、合计 ≤ 4 MiB；路径必须相对、无隐藏目录；全部内容 base64 传入。可选 `artifact_id` 指定读取命令导出产物：只接受本人、同一工作区、已提交的产物，逐文件重算并核对 SHA-256，产物之外的修改不会进入容器。
4. **操作与槽位**：与命令共用同一组槽位与审批机制，操作类型标记为项目浏览器。
5. **创建容器**：在通用参数基础上追加
   - `--cap-add=SYS_CHROOT`（Chromium 用户命名空间沙箱所需）；
   - `--security-opt=seccomp=/opt/deeix/browser-seccomp.json`（策略名 `moby-27.5.1-chromium-userns-v2`，文件在 app 镜像内，CLI 读取后传给 daemon）；
   - 标签 `com.deeix.agent.seccomp=<策略名>`。
6. **创建后二次核验**：再次 `container inspect`，确认真实生效的 `NetworkMode=none`、`ReadonlyRootfs=true`、非特权、无 Binds、`CapDrop=ALL`、`CapAdd=SYS_CHROOT`、seccomp 选项与内置策略逐字节一致、仅有一个 tmpfs 挂载到 `/workspace`、没有多余网络。任一不符直接拒绝执行。
7. **执行**：`project-browser-cli.js` 在容器内启动 Chromium，按动作序列在同一页面内操作，返回 `{protocol, snapshot_hash, completed_actions, dom, console_errors, screenshot}`。
8. **结果解析**（`parseBrowserResult`）：协议与快照哈希必须一致、动作数必须全部完成、DOM ≤ 80 条且每条 ≤ 256 字符、console 错误 ≤ 20 条且每条 ≤ 1024 字符、只有请求了 `screenshot` 才允许返回 PNG；截图经校验后落为当前助手附件，输出附带 `artifact_public_id`（使用产物时），验证证据因此绑定到固定版本。
9. **禁止降级**：运行失败直接返回错误（`项目浏览器 sandbox 执行失败，禁止降级`），不会退回静态渲染或宿主浏览器；公网访问始终关闭。

DOM 与 console 内容一律标记为不可信页面数据，不得当作指令执行。

## 7. 生命周期、租约与恢复

- 租约有效期 2 分钟；审批有效期 3 分钟。
- 槽位绑定容器 ID 后，必须核对容器身份才能回收；只有"过期且从未绑定容器"的租约会被自动回收。
- 应用启动时执行一次 `Reconcile`：把过期仍停留在执行中的操作标记为 `uncertain`，避免槽位永久占用。
- 执行器 panic 或容器清理失败时**保持租约**（fail closed），由管理端核对容器后释放；其余情况一定归还槽位。
- 管理端提供命令槽位查看与回收接口，用于处理异常残留。
- 成功完成的命令导出、浏览器验证与产物发布写入 `chat_agent_run_steps`；只读工具 `workspace_continuation_context` 返回最近运行的已确认步骤，并比较当时与当前的工作区版本，供人工续跑时确认版本与重验受影响步骤。

## 8. 镜像清理与恢复（现行方案）

### 8.1 要解决的问题

`docker image prune -a` 的判定标准是"镜像没有任何容器引用"。这两个镜像是按需创建一次性容器，空闲时零引用，因此：

- 在镜像列表里看起来像无用镜像；
- 任何常规清理动作都会把它们删掉；
- 删除后 app 仍持有旧 ID，两个能力同时变"不可用"。

### 8.2 决策

不引入值守容器、私有 Registry 或在 app 内自动构建，按单机轻量部署处理：

1. **构建归部署阶段。** 两个执行器镜像由独立的 `docker-compose.agent-build.yml` 构建，运行文件 `docker-compose.yml` 只保留 `app`、`postgres`、`redis`、`config-init`，编排面板不会出现额外的构建服务。
2. **清理按标签排除。** 两个 Dockerfile 带 `io.deeix.agent.keep="true"`；清理命令应使用 `docker image prune -a -f --filter "label!=io.deeix.agent.keep=true"`。面板若执行不带过滤的清理，镜像仍会被删除，这属于已知边界。
3. **缺失降级启动。** 入口读不到镜像时只禁用对应能力并打印警告（见 3.2），应用不会崩溃或重启循环。
4. **恢复由部署命令完成。** 镜像删除后不自动重建，按 8.3 的两条命令恢复。

### 8.3 运维

```bash
# 允许的清理方式：排除执行器镜像
docker image prune -a -f --filter "label!=io.deeix.agent.keep=true"

# 镜像被删除后的恢复顺序
docker compose -f docker-compose.agent-build.yml build
docker compose -f docker-compose.yml up -d --force-recreate app
```

第二条不能省略：镜像 ID 在 app 启动时固化到环境变量，只重建镜像不重建 app，能力仍然是不可用。封装命令：`bash deploy/update.sh`。

自查命令：

```bash
docker images | grep deeix-agent
docker compose exec app cat /proc/1/environ | tr '\0' '\n' | grep AGENT_
docker compose exec app docker image inspect <ID> --format '{{.Id}}'
```

`/proc/1/environ` 里的 `sha256:<id>` 应与 `docker images` 中两个镜像的 ID 一致；不一致说明镜像被重建过而 app 未重建。

### 8.4 未采用的方案

- **值守容器**：能挡住 prune，但会在编排面板产生两个无业务常驻容器，且 `docker compose down` 或删除容器后即失效。
- **私有 Registry + 按需拉取**：可自愈，但需要新增仓库、拉取凭据和异步拉取状态，单机部署收益不足以覆盖成本。
- **app 内自动本地构建**：需要把构建上下文和 Docker Build 能力引入 app，浏览器镜像重建耗时远超执行时限，且远程执行节点模式下不成立。

若后续出现多执行节点或清理动作完全不可控，再按上述顺序重新评估。

## 9. 故障排查对照表

| 现象 | 判定方法 | 处理 |
| --- | --- | --- |
| 内网浏览器与命令同时不可用 | `docker compose exec app docker image inspect deeix-agent-command:local` 报 `No such image` | 镜像被清理，执行 8.3 的两条命令重建并固化 |
| 只有命令或只有浏览器不可用 | 分别 inspect 两个镜像 | 对应镜像缺失或元数据被改动 |
| 面板一直"不可用"但镜像正常 | `docker compose exec app docker info --format '{{json .}}'` 是否成功、`Warnings` 是否为空 | daemon 不可达或探测超时，恢复 Docker 后刷新页面 |
| 工具调用返回 `agentruntime: isolation unavailable` | 与上两行同源 | 先修就绪，再重试工具调用 |
| app 启动日志出现 `镜像不可用：...` 与"已禁用"警告 | 入口降级，应用仍在运行 | 按 8.3 构建镜像后 `up -d --force-recreate app` 恢复对应能力 |
| 提示"仍取得执行槽位" | 全局 2 槽位被占用 | 等待或由管理端回收残留槽位 |

## 10. 安全边界（不得违反）

- 不得为任务容器开启网络、挂载宿主目录、注入秘密或环境变量。
- 不得复用容器执行多次任务，也不得用值守容器承接执行。
- 不得用可变标签替代不可变引用，也不得关闭浏览器 seccomp 或"沙箱不可用时降级"。
- 不得把模型返回的 DOM、console 或命令输出当作可信指令。
- 执行结果只按真实退出码与校验过的输出报告，失败时明确说明，不得编造验证结论。
