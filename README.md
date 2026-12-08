<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./apps/web/public/logo-white.svg" />
    <img src="./apps/web/public/logo-black.svg" alt="DEEIX Chat" width="160" />
  </picture>
</p>

<p align="center">
  企业级模型路由、对话、文件、工具、计费、身份和运维的一体化 AI 平台。
</p>

<p align="center">
  <a href="./docs/README.en.md">English</a> | 简体中文
</p>

<p align="center">
  <a href="https://deeix.com"><img alt="官网" src="https://img.shields.io/badge/官网-deeix.com-black" /></a>
  <a href="https://deeix.com/zh/docs/deeix-chat/quickstart"><img alt="快速安装教程" src="https://img.shields.io/badge/快速安装-教程-0f766e" /></a>
  <a href="https://t.me/deeix_chat"><img alt="Telegram" src="https://img.shields.io/badge/Telegram-deeix_chat-26A5E4?logo=telegram&logoColor=white" /></a>
  <a href="https://x.com/DEEIX_AI"><img alt="推特 / X" src="https://img.shields.io/badge/X-%40DEEIX_AI-black?logo=x&logoColor=white" /></a>
  <a href="https://www.apache.org/licenses/LICENSE-2.0"><img alt="开源协议" src="https://img.shields.io/badge/License-Apache%202.0-blue" /></a>
  <img alt="Next.js" src="https://img.shields.io/badge/Next.js-16-black" />
  <img alt="React" src="https://img.shields.io/badge/React-19-149eca" />
  <img alt="Go" src="https://img.shields.io/badge/Go-1.26-00add8" />
</p>

## 项目简介

DEEIX Chat 是一款开源可部署的 AI 平台，面向需要长期、稳定、统一使用多模型能力的个人、团队与企业。它用一个清晰的使用入口承载多个上游模型和服务商，将多模态对话、模型路由、文件与 RAG、MCP 工具、用量计费、身份认证、审计日志和运维控制整合到同一个产品中。

系统围绕简单部署、高效静态分发和低资源的运行时占用设计，轻量而不简陋、克制而不缺能力、开放而不失秩序。

## 个人 Fork 与二次开发说明

本仓库是基于 [DEEIX Chat](https://github.com/DEEIX-AI/DEEIX-Chat) 的个人 Fork 和二次开发项目，由个人独立维护，不代表 DEEIX Chat 官方发行版本。当前 Web 与后端已同步至官方 v0.4.6；桌面端不在本 Fork 维护范围内，代码基线停留在 v0.4.4，仅由发布脚本保持版本字段一致。在保持上游目录结构与升级路径的前提下重新落地并增强了下列二次开发能力，具体修改记录请以本仓库提交历史为准。

个人上游渠道（BYOK）、用户模型管理与用户模型路由等能力，已由上游官方的个人上游渠道体系原生承接，本 Fork 不再单独维护对应实现。

### 二改核心能力

本 Fork 的二次开发集中在两条主线：**让 AI 能创作（创作画布）**，以及**让 AI 能干活（Agent 工作区）**，其余改动都是围绕这两条主线补齐的工程能力。

#### 创作画布：从一个想法到一段成片

一张无限画布，把「提示词 → 参考素材 → 图像 / 视频生成 → 剪辑 → 导出」串成可连线的节点图，全流程在同一页面完成：

- **节点即工作单元**：文本、参考图 / 参考视频 / 参考音频、图像生成、视频生成、时间线、输出七类节点；连线表达依赖关系，连接点固定在节点左右两侧，时间线的输出还可以接回视频生成做二次创作。
- **生成与编辑**：图像支持局部重绘、扩图（选区可超出原图）与裁剪，编辑描述直接写进生成节点；视频支持首尾帧、时长、分辨率与流式预览帧；参数面板提供比例图示、自定义分辨率与 3~7 行提示词输入。
- **时间线剪辑**：视频 / 音频双轨并可自定义轨道；片段可在同类型轨道间自由拖动，同轨不重叠、以插入方式后移；按播放头精确分割并支持撤销 / 重做；悬停与播放即时预览，可进入全屏编辑按时间线连续播放整片。
- **截帧与音频**：一键截取首帧 / 尾帧 / 自定义帧，分离音频；成片由后端 ffmpeg 拼接画面并混入独立音频轨。
- **画布效率**：文件拖入即导入、悬浮素材工具栏、双击改名、对齐吸附与参考线、框选 / 拖动一键切换（按住 Ctrl 临时反转）、编组自动排版（素材在左、生成在右）、重置视图定位内容、跨项目复制粘贴节点与完整撤销栈。

<p align="center">
  <img src="./docs/assets/screenshots/SnowShot_2026-11-12_18-06-58.png" alt="创作画布总览：编组、素材节点与生成结果" width="100%" />
</p>
<p align="center">
  <img src="./docs/assets/screenshots/SnowShot_2026-11-12_18-08-13.png" alt="素材悬浮工具栏与提示词对话框" width="49.45%" />
  <img src="./docs/assets/screenshots/SnowShot_2026-11-12_18-09-10.png" alt="时间线双轨剪辑与预览" width="49.45%" />
</p>

#### AI Agent：把对话变成可交付的工作

- **项目即工作区**：项目对话绑定真实文件工作区，Agent 通过专属工具创建、读取、搜索、片段修改、删除与归档打包，不在对话里堆代码，产物以文件卡片交付。
- **IDE 式资源管理器与代码编辑**：文件树、多选操作、右键菜单、ZIP 导入导出、路径感知拖放；打开的文件以标签页与 CodeMirror 编辑，并按轮次展示合并后的 Diff。
- **隔离执行环境**：一次性、断网的 Docker 任务运行工作区命令与 Playwright Chromium 项目浏览器，支持受控点击 / 填写 / 按键 / 等待、DOM 摘要与截图附件，并强制资源限额与失败关闭的就绪检查。
- **显式产物与条件发布**：命令可声明导出路径，服务端在容器销毁前复制并校验（普通文件、大小上限、SHA-256、拒绝符号链接），提交为不可变产物；产物支持鉴权下载、供项目浏览器按 `artifact_id` 验证，并经用户审批后按“源快照未变 + 目标版本匹配”条件写回工作区，冲突时保留产物。
- **中断续跑**：命令导出、浏览器验证与产物发布等已确认步骤持久化；`workspace_continuation_context` 可读取最近运行步骤并比对当时与当前的工作区版本，人工续跑前先确认版本、重验受影响步骤。
- **三级权限**：手动审批、自动审批、完全访问；客户端只提交模式，服务端统一归一化为可编辑文件与执行代码，仅审批方式不同。
- **回退与交付**：消息回退会连带恢复工作区文件快照；非项目会话的产物也能通过限时签名链接逐文件下载或打包 ZIP。
- **长任务可靠性**：生成槽位排队与回收、媒体产物重查与重试，减少生成成功但结果丢失的情况。

#### 其他增强

- 画布节点类型注册表化：尺寸、端口、连线规则、主题色与工具入口都由注册表派生，新增节点类型只需一条配置。
- 画布内 HTML 预览节点与画布上下文注入（把当前节点与连线摘要随提示词提交）。
- 隔离 Agent 的工作区 HTML/SVG 实时预览，预览脚本无法访问应用数据。
- 用户模型与渠道协议预设、每会话系统提示词、生成文件与上传文件分离、Ultra 推理档位与发送快捷键编辑等细节增强。

![DEEIX Chat 工作区](./docs/assets/screenshots/DEEIX-Chat.jpg)

## 核心能力

| 模块 | 能力 |
| --- | --- |
| 对话体验 | 面向日常高频使用的多模态对话界面，支持流式响应、多分支、重试、编辑、反馈、分享、富文本渲染和可追踪的模型执行信息。 |
| 模型与路由 | 以平台模型为统一入口管理上游渠道、真实模型、路由绑定、优先级、权重、熔断、厂商映射和能力配置，降低多供应商接入后的维护成本。 |
| 协议与适配 | 统一适配 OpenAI、Anthropic、Google/Gemini、xAI、OpenRouter 和 OpenAI 兼容协议，覆盖文本、图片、工具和不同厂商的原生能力差异。 |
| 文件与检索 | 提供文件上传、预览、提取、OCR、存储配额、全文注入、分片、向量嵌入和语义检索能力，让文件内容自然进入对话上下文。 |
| 工具生态 | 同时支持 MCP Server 和厂商官方原生工具，覆盖工具发现、启停、用户选择、执行限制、结果渲染和调用链路追踪。 |
| 上下文与记忆 | 支持消息窗口、Token 预算、压缩摘要、会话记忆、长期记忆和 RAG 证据记录，在可控成本下维持连续对话体验。 |
| 计费与支付 | 内置模型定价、工具按次定价、订阅、充值、余额、用量账本、计费快照、Stripe Checkout、易支付和 Webhook 校验。 |
| 身份与安全 | 覆盖本地账号、会话管理、HttpOnly Refresh Cookie、2FA/TOTP、可信设备、SSO/OIDC/OAuth、联系方式验证和敏感信息加密。 |
| 管理与审计 | 后台集中管理用户、角色、上游、模型、路由、价格、订阅、余额、调用日志、审计日志、认证事件和系统事件。 |
| 部署与运维 | 支持单运行时托管前端与 API、Docker 部署、SQLite 或 PostgreSQL、内存缓存或 Redis、S3 兼容存储、Swagger、结构化日志、版本接口、GeoIP 和 OpenTelemetry。 |

<p align="center">
  <img src="./docs/assets/screenshots/DEEIX-Chat-Image.png" alt="DEEIX Chat 图片生成" width="49.45%" />
  <img src="./docs/assets/screenshots/DEEIX-Chat-Dark.png" alt="DEEIX Chat 深色模式" width="49.45%" />
</p>

<p align="center">
  <img src="./docs/assets/screenshots/DEEIX-Chat-Usage.png" alt="DEEIX Chat 用量与计费" width="32.3%" />
  <img src="./docs/assets/screenshots/DEEIX-Chat-Artifacts.png" alt="DEEIX Chat Artifacts" width="32.3%" />
  <img src="./docs/assets/screenshots/DEEIX-Chat-Html.png" alt="DEEIX Chat HTML 渲染" width="32.3%" />
</p>

## 系统架构与技术栈

DEEIX Chat 采用前后端分离开发、单运行时部署的结构。前端构建为静态资源后由 Go 服务统一托管，API、权限、模型路由、文件、计费和审计等后端能力由同一个运行时提供；文档提取、OCR 等重型能力以可选服务接入，避免基础部署过重。

```mermaid
flowchart TB
  Browser["用户 / 管理员浏览器"]

  subgraph Frontend["前端构建"]
    Web["Next.js 16 / React 19<br/>Chat UI / Admin Console"]
  end

  subgraph Backend["Go 单运行时"]
    Static["静态资源托管"]
    HTTP["Gin HTTP API"]
    App["Application<br/>权限 / 路由 / 文件 / 计费 / 审计"]
    Infra["Infra Adapters<br/>协议 / 数据 / 缓存 / 存储"]
  end

  subgraph External["外部能力"]
    Providers["模型服务商<br/>OpenAI / Anthropic / Google / xAI / OpenRouter"]
    Tools["工具服务<br/>MCP / 官方原生工具"]
    Extractors["可选文件处理<br/>Tika / Docling / OCR"]
  end

  subgraph Data["数据与存储"]
    DB["PostgreSQL + pgvector<br/>或 SQLite + sqlite-vec"]
    Cache["Redis<br/>或内存缓存"]
    Storage["本地文件系统<br/>或 S3 兼容存储"]
  end

  Web --> Static
  Browser --> Static
  Browser --> HTTP
  HTTP --> App
  App --> Infra
  Infra --> Providers
  Infra --> Tools
  Infra --> Extractors
  Infra --> DB
  Infra --> Cache
  Infra --> Storage
```

| 层面 | 职责 | 主要技术 |
| --- | --- | --- |
| 前端 | 用户对话、后台管理、静态构建 | Next.js 16、React 19、TypeScript、Tailwind CSS、Shadcn/UI、Streamdown、KaTeX、Mermaid、Recharts、Motion |
| 后端运行时 | API、认证授权、业务编排、协议适配、静态资源托管 | Go 1.27、Gin、Gorm、Swagger、OpenTelemetry、Zap |
| 数据与缓存 | 领域数据、向量检索、会话状态、运行时缓存 | PostgreSQL、pgvector、SQLite、sqlite-vec、Redis、内存缓存 |
| 文件与存储 | 上传文件、生成文件、对象存储和本地持久化 | 本地文件系统、S3 兼容对象存储 |
| 文件处理 | 文本提取、OCR、文档解析和 LLM OCR 回退 | 内置提取、Apache Tika、Docling、RapidOCR、Tesseract OCR、Paddle OCR、云 OCR 适配、MinerU |
| 工具协议 | MCP 工具接入和厂商官方原生工具调用 | MCP Streamable HTTP JSON-RPC、Provider Native Tools |
| 部署运行 | 单节点轻量部署或多节点生产部署 | Docker、Docker Compose、SQLite/内存缓存、PostgreSQL/Redis |

后端内部保持清晰分层：`backend/cmd/server` 是可执行入口，`backend/internal/cli` 负责进程启动，`backend/internal/app` 负责应用装配和依赖注入，`backend/internal/transport/http` 负责 HTTP 边界。请求随后经过 `application` 用例层，依赖消费方定义的 `repository` 或 `ports` 接口，再由 `infra` 提供具体实现。数据层按领域前缀组织表结构，财务流水、审计日志、系统事件和高增长向量数据保持独立事实源。

## 仓库目录

```text
.
├── backend/                  # Go API 与单运行时服务
│   ├── cmd/server/            # 可执行入口
│   ├── internal/
│   │   ├── cli/               # 进程启动
│   │   ├── app/               # 依赖注入与生命周期
│   │   ├── application/       # 用例与业务编排
│   │   ├── domain/            # 业务概念与规则
│   │   ├── ports/              # 外部集成契约
│   │   ├── repository/         # 持久化契约
│   │   ├── infra/              # 持久化、缓存、存储和服务商适配
│   │   ├── transport/http/     # Handler、DTO、中间件和路由
│   │   └── shared/             # 响应、安全等横切代码
│   └── docs/                  # 生成的 Swagger 文件
├── apps/                     # 客户端应用（每个平台一个目录）
│   ├── web/                  # Next.js App Router 与静态导出
│   └── desktop/              # Tauri 2 桌面壳：托盘、深链接、自动更新、系统 keychain
│       ├── app/              # 路由入口和布局
│       ├── features/         # 按业务域组织的 UI 与客户端流程
│       ├── entities/         # 可复用业务实体
│       ├── shared/           # API、认证、UI、hooks、模型和工具
│       ├── components/       # 基础 UI 与视觉组件
│       └── public/           # 静态资源
├── packages/
│   ├── api-contract/         # 生成的 TypeScript API 契约（所有客户端的唯一来源）
│   └── core/                 # Web / 桌面 / 移动端共享的平台无关客户端逻辑
├── deploy/                    # Docker 资源：配置模板与可选文档处理服务
├── data/                      # Docker 部署数据（storage、app、postgres、redis）
├── docs/                      # 项目指南和截图
├── Dockerfile                 # 前后端生产镜像
└── docker-compose.yml         # 唯一部署入口（本地编译镜像）
```

`apps/web/` 和 `backend/` 是由 pnpm 与 Turborepo 管理的独立工作区。`packages/api-contract/` 通过生成的 Swagger 类型连接两者；修改 HTTP 契约时先更新 Go 传输层，再重新生成共享包。`packages/core/` 存放必须在各端保持一致的客户端逻辑，禁止引入任何 UI 或平台框架。平台边界与规则见 [docs/ARCHITECTURE.md](ARCHITECTURE.md)。

## 开发前置条件

- Node.js 26.12.1 或更高版本——本 Fork 构建与部署所用的补丁版本线；`.nvmrc`、CI 与 Docker 镜像都固定在该版本。
- pnpm 10.17.0（`npm install -g pnpm@10.17.0`；Node 26 不再内置 Corepack）。
- Go 1.27.3，用于后端开发。
- Docker Engine 与 Docker Compose v2，用于容器部署或启动本地 PostgreSQL/Redis。

Docker 部署会在容器内启动 PostgreSQL 和 Redis。在 Docker 之外，默认开发配置要求本机可访问 PostgreSQL 和 Redis。

## 快速开始

> 快速安装教程：[快速开始](https://deeix.com/zh/docs/deeix-chat/quickstart)。

### 本地开发

本地开发适合改动源码并分别启动前后端。默认配置连接本机 PostgreSQL 和 Redis；如果不想在本机准备 PostgreSQL 和 Redis，建议直接使用下面的 Docker 部署，它会在容器内启动这两个服务。

1. 准备后端配置：

```bash
cp deploy/config.example.yaml config.yaml
```

根据本机环境调整 `config.yaml` 中的 `database.postgres.dsn`、`database.redis.*` 和公开访问地址。

2. 安装工作区依赖并准备前端环境：

```bash
pnpm install
cp apps/web/.env.example apps/web/.env.local
```

3. 同时启动前端和后端：

```bash
make dev
```

`make api`、`make web`、`make desktop` 单独启动某一端；`make help` 列出全部目标。

前端请求后端使用 `NEXT_PUBLIC_API_BASE_URL`。本地开发时确认 `apps/web/.env.local` 中包含：

```env
NEXT_PUBLIC_API_BASE_URL=http://127.0.0.1:8080
```

服务地址与探针：

| 服务 | 地址 |
| --- | --- |
| 前端 | `http://localhost:3000` |
| API | `http://localhost:8080` |
| 存活探针 | `http://localhost:8080/healthz` |
| 就绪探针 | `http://localhost:8080/readyz` |
| 版本接口 | `http://localhost:8080/api/v1/version` |
| Swagger（仅开发环境） | `http://localhost:8080/swagger/index.html` |

不配置 `NEXT_PUBLIC_API_BASE_URL` 时，本地默认指向 `localhost:8080`；同源部署默认请求当前 origin。

### 工作区命令

根目录的 `Makefile` 是唯一入口，所有目标都在仓库根目录执行，底层再分发给 pnpm / turbo / cargo / go：

| 命令 | 用途 |
| --- | --- |
| `make dev` | 以监听模式同时启动前端和后端。 |
| `make api` / `make web` / `make desktop` | 单独启动某一端。 |
| `make check` | 全工作区的 lint、类型、架构与版本检查。 |
| `make test` | 全工作区测试。 |
| `make build` | 静态前端、后端二进制、桌面端（turbo 缓存）。 |
| `make build-desktop` / `make release-desktop` | 本地快速 `.app` / 签名发版包。 |
| `make verify` | check + test + build，即 CI 跑的内容。 |
| `make api-docs` | 重新生成 Swagger 与 TypeScript API 类型。 |
| `make version` / `make version-check` | 同步／校验版本号、Cargo.lock 与生成的 Swagger／TypeScript API 契约。 |

同一组动作也以 pnpm 脚本存在（`pnpm dev:api`、`pnpm check` …），CI 直接用它们。

前端以静态资源形式导出，`pnpm build` 会把浏览器产物写入 `apps/web/out`。生产镜像中的 Go 服务，或配置了 `server.frontend_dist_dir` 的 Go 服务，可以直接托管该目录。

### Docker 部署

Docker 部署只有运行入口 [`docker-compose.yml`](./docker-compose.yml)；执行器镜像由 [`docker-compose.agent-build.yml`](./docker-compose.agent-build.yml) 单独构建，不参与运行。无需复制配置、overlay 或手填镜像 digest：

```bash
# 构建应用镜像
docker compose -f docker-compose.yml build
# 构建两个执行器镜像（只产出镜像，不创建容器）
docker compose -f docker-compose.agent-build.yml build
# 仅首次安装或需要重建配置时执行一次初始化；run --rm 结束后容器自动删除
docker compose -f docker-compose.yml run --rm config-init
# 启动常驻服务
docker compose -f docker-compose.yml up -d
```

首次安装由一次性 `config-init` 生成根 `config.yaml`、数据库密码和 JWT/加密密钥；已有配置与 secret 不覆盖。`up -d` 只创建 `app`、`postgres`、`redis` 三个常驻容器：执行器镜像由独立构建文件产出，不会出现在运行项目的服务列表里，`config-init` 只在显式执行初始化命令时运行。已初始化过的部署更新时只需重新 build 后 `up -d`；执行器镜像重建后需 `up -d --force-recreate app`。镜像被清理时的恢复方式见 [deploy/README.md](deploy/README.md)。

执行器镜像空闲时没有容器引用，容易被无过滤的 `docker image prune -a` 删除。除了给镜像打 `io.deeix.agent.keep` 标签并按标签过滤清理，还可以在宿主侧周期执行 `bash deploy/ensure-agent-images.sh`：镜像缺失或 app 固化的 ID 过期时自动重建并重建 app 容器，详见部署说明。

| 项目 | 取值 |
| --- | --- |
| 镜像 | 由 compose 本地构建（`deeix-chat:local`、`deeix-agent-command:local`、`deeix-agent-browser:local`） |
| 配置 | `./data/agent-deploy/config.yaml`，只读挂载并由 app 读取 |
| 服务 | `app`、`postgres`（`pgvector/pgvector:pg16`）、`redis`（`redis:7-bookworm`） |
| 网络 | `deeix-chat-network` |
| 宿主机端口 | `3700` 映射到容器 `8080` |

执行模式：同机默认挂载宿主 `/var/run/docker.sock`，等同于把宿主高权限交给 `app`；独立节点通过 `AGENT_DOCKER_HOST`（TCP 需 TLS）和 `DEEIX_DOCKER_SOCKET=/dev/null` 连接，不挂宿主 socket。已在 Linux Docker 实测通过 Compose 启动、隔离命令执行与项目浏览器截图；公网浏览器、持久任务队列与物理清理仍未开放。

#### 数据与持久化

所有有状态路径都以绑定目录形式落在项目根目录，布局与旧版本一致：

| 数据 | 宿主机路径 | 容器路径 |
| --- | --- | --- |
| 上传文件和生成文件 | `./data/storage` | `/app/storage` |
| 应用数据目录 | `./data/app` | `/app/data` |
| PostgreSQL 数据 | `./data/postgres` | `/var/lib/postgresql/data` |
| Redis 数据 | `./data/redis` | `/data` |

旧版本留下的 `./data` 目录可以直接复用：PostgreSQL 镜像和磁盘布局都没有变化，不需要导出再导入。`deeix_chat` 角色及其密码由 `docker-compose.yml` 固定，必须与已有 `./data/postgres` 中保存的密码保持一致。启动前请先停掉旧容器，避免两个进程同时占用数据目录。

常用操作都在项目根目录执行：

```bash
docker compose logs -f app       # 跟踪应用日志
docker compose restart app      # 改完 config.yaml 后重启
docker compose down             # 停止整套服务，保留 ./data
```

#### 配置

配置优先级是：`环境变量 > config.yaml > 代码内置默认值`。`config.yaml` 负责品牌与静态基础设施、安全配置，例如品牌资源、服务地址、数据库、缓存、存储、GeoIP、Trace、JWT 和加密密钥。运行时业务配置存储在数据库中，并通过后台管理修改。

[`deploy/config.example.yaml`](./deploy/config.example.yaml) 是唯一的配置模板。它的数据库和 Redis 取值已经指向 `postgres` 与 `redis` 服务名，复制为根目录 `config.yaml` 后即可配套使用。公网部署前请把 `security.jwt_secret`、`security.data_encryption_key` 换成强随机值，将 `app.env` 设为 `prod`，并设置 `server.public_api_base_url`、`server.public_web_base_url` 和 `server.cors_allow_origin`。

`APP_ENV` 支持 `dev`/`development` 和 `prod`/`production`，内部会规范化为 `dev` 或 `prod`；未配置时默认 `prod`。`dev` 只用于本地开发；公网生产部署应保持 `APP_ENV=prod` 或 `APP_ENV=production` 并使用生产密钥。

#### 可选安装服务

这些服务不是必须安装。只有在后台或 `config.yaml` 中启用对应文件处理能力时才需要启动。
这些服务位于 `deploy/services/`，会接入 `deeix-chat-network`；请先启动上面这套根目录 compose，或手动执行 `docker network create deeix-chat-network`。在 `deploy/` 目录内执行：

```bash
docker compose -f services/tika/docker-compose.yml up -d
docker compose -f services/tesseract/docker-compose.yml up -d --build
docker compose -f services/docling/docker-compose.yml up -d --build
```

默认本地地址：

| 服务 | 地址 | 用途 |
| --- | --- | --- |
| Tika | `http://127.0.0.1:9998` | 文档文本提取 |
| Tesseract OCR | `http://127.0.0.1:8004/ocr` | OCR 服务 |
| Docling | `http://127.0.0.1:8005/ocr` | 文档/OCR 提取 |

`deploy/services/rapidocr` 当前提供 Dockerfile 和服务入口，但还没有 compose 文件。如果选择 RapidOCR，需要自行补 compose 或手动运行。

### 分离部署

当前端和后端分别暴露在不同公网地址时使用分离部署，例如 `https://chat.example.com` 和 `https://api.example.com`。

1. 配置公开地址。

   - 前端构建变量：`NEXT_PUBLIC_API_BASE_URL=https://api.example.com`
   - 后端配置：`server.public_api_base_url=https://api.example.com`
   - 后端配置：`server.public_web_base_url=https://chat.example.com`
   - 后端配置：`server.cors_allow_origin=https://chat.example.com`

   Docker 镜像构建时需要传入前端 API 地址：

   ```bash
   docker build --build-arg NEXT_PUBLIC_API_BASE_URL=https://api.example.com -t deeix-chat .
   ```

2. 构建并发布前端。

   ```bash
   pnpm install
   NEXT_PUBLIC_API_BASE_URL=https://api.example.com pnpm --filter @deeix/web build
   ```

   静态产物在 `apps/web/out`，可由 Nginx、CDN、对象存储或任意静态服务托管。如需由 Go 后端托管前端，把 `apps/web/out` 放到 `server.frontend_dist_dir` 指向的目录；Docker 镜像默认是 `/app/frontend/out`。

3. 配置 CDN 规则。

   | 路径 | 规则 |
   | --- | --- |
   | `/_next/static/*` | 缓存 1 年，并启用 immutable 静态资源缓存。 |
   | `/logo*.svg`、`/*.ico`、`/*.png`、`/*.jpg`、`/*.webp`、`/*.woff2` | 缓存 1 天到 30 天。 |
   | `/`、`/*.html`、`/login*`、`/auth*`、`/chat*`、`/recent*`、`/files*`、`/knowledge-bases*`、`/library*`、`/settings*`、`/admin*`、`/share*`、`/preview*` | 不做长期缓存，建议使用 `no-cache` 或较短 TTL。 |
   | `/api/*`、`/healthz`、`/readyz`、`/swagger/*` | 绕过 CDN 缓存，并完整转发请求头、方法、查询参数和请求体。 |

   如果 CDN 从对象存储托管 `apps/web/out`，需要开启路由回退，让无扩展名地址能命中导出的 `index.html`，例如 `/chat` -> `/chat/index.html`。

### 启动后检查与首次登录

应用启动后，先确认存活、就绪、挂载配置文件和启动日志。Docker 部署可用：

```bash
curl http://localhost:3700/healthz
curl http://localhost:3700/readyz
docker compose exec app ls -l /app/config.yaml
docker compose logs app
```

只有 `APP_ENV=dev` 或 `APP_ENV=development` 时才会注册 Swagger；生产部署不会暴露 Swagger UI 路由。

如果数据库中还不存在超级管理员，后端会在首次启动时自动创建初始管理员，并且只在创建当次输出一次初始密码。

| 项目 | 说明 |
| --- | --- |
| 初始用户名 | `admin` |
| 初始密码 | 查看后端启动日志，搜索 `bootstrap superadmin created`，读取其中的 `password` 字段。 |
| 首次登录 | 系统会要求修改用户名和密码。 |
| 后续变更 | 通过账户流程或后台管理完成；不会通过 `config.yaml` 修改。 |

如果数据库中已经存在超级管理员，服务不会重新生成或再次输出初始密码。

## 配置说明

> 完整配置说明：[配置说明](https://deeix.com/zh/docs/deeix-chat/configuration)。

后端配置分为静态运行配置和运行时业务配置。静态运行配置用于描述品牌以及服务启动所需的基础设施、安全和存储参数，由 `config.yaml` 与环境变量提供；运行时业务配置用于认证、会话、模型、文件、计费等产品能力，写入 `system_settings` 并通过后台管理维护。环境变量会覆盖配置文件中的同名项，适合容器化、分离部署和密钥注入场景。

后端启动时会按运行目录解析默认配置文件：从仓库根目录启动读取 `config.yaml`，从 `backend/` 目录启动读取 `../config.yaml`。Docker 部署将根目录 `config.yaml` 只读挂载到容器内 `/app/config.yaml`；如果配置文件放在其他位置，请使用 `CONFIG_FILE` 指向实际运行环境可访问的路径。最终生效优先级是 `环境变量 > config.yaml > 代码内置默认值`。

前端品牌同样属于运行时配置。在 `config.yaml` 中设置 `branding` 后重启应用即可生效，无需重新构建前端或 Docker 镜像。详见[自定义品牌资源](./docs/BRANDING.md)。

静态配置环境变量：

| 所属域 | 环境变量 | 说明 |
| --- | --- | --- |
| 前端构建 | `NEXT_PUBLIC_API_BASE_URL` | 浏览器请求后端 API 的地址；本地写入 `apps/web/.env.local`，分离部署在构建时传入。 |
| 配置文件 | `CONFIG_FILE` | 可选配置文件路径；Docker 场景应填写容器内路径。 |
| 应用 | `APP_NAME` | 应用名称。 |
| 应用 | `APP_ENV` | 运行环境，支持 `dev`/`development` 和 `prod`/`production`；未配置时默认 `prod`。 |
| HTTP 服务 | `HTTP_PORT` | API/运行时端口。 |
| HTTP 服务 | `CORS_ALLOW_ORIGIN` | 允许跨域访问的来源，多个来源用逗号分隔。 |
| HTTP 服务 | `TRUSTED_PROXIES` | 可信代理 CIDR 列表。 |
| HTTP 服务 | `PUBLIC_API_BASE_URL` | 对外 API 地址，用于链接、回调和公开地址生成。 |
| HTTP 服务 | `PUBLIC_WEB_BASE_URL` | 对外 Web 地址，用于链接、回调和公开地址生成。 |
| HTTP 服务 | `FRONTEND_DIST_DIR` | 前端静态产物目录。 |
| HTTP 服务 | `HTTP_READ_HEADER_TIMEOUT_SECONDS` | HTTP 读取请求头超时。 |
| HTTP 服务 | `HTTP_READ_TIMEOUT_SECONDS` | HTTP 请求读取超时。 |
| HTTP 服务 | `HTTP_IDLE_TIMEOUT_SECONDS` | HTTP keep-alive 空闲超时。 |
| HTTP 服务 | `HTTP_MAX_HEADER_BYTES` | HTTP 请求头最大字节数。 |
| 安全 | `JWT_SECRET` | JWT 签名密钥。 |
| 安全 | `DATA_ENCRYPTION_KEY` | 上游 API Key、用户自带的服务商 Key、SSO Secret、MCP Token、敏感设置和 TOTP Secret 的加密密钥材料。不要直接替换，见 `DATA_ENCRYPTION_KEYS_PREVIOUS`。 |
| 安全 | `DATA_ENCRYPTION_KEYS_PREVIOUS` | 当前 `DATA_ENCRYPTION_KEY` 之前用过的密钥，逗号分隔。用它们加密的数据仍可读取；配置期间，服务每次启动后都会在后台把这些数据改用当前密钥重新加密。日志出现 `data_encryption_key_rotation_completed` 后即可移除。 |
| 安全 | `SSRF_PROTECTION_ENABLED` | 是否启用出站 SSRF 防护。 |
| 安全 | `SSRF_ALLOWED_HOSTS` | 部署级集成或可信私网重定向目标的主机名，逗号分隔。 |
| 安全 | `SSRF_ALLOWED_CIDRS` | 部署级集成或可信私网重定向目标的 CIDR 网段，逗号分隔。 |
| 网络 | `HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY` | 标准出站代理环境变量，开启或关闭 SSRF 防护都会生效；不支持 `ALL_PROXY`。启动日志会记录生效的代理（`outbound_proxy_enabled`）；修改后需重启。 |
| 安全 | `TURNSTILE_SITEVERIFY_URL` | Cloudflare Turnstile siteverify 端点。 |
| 数据库 | `DATABASE_DRIVER` | `postgres` 或 `sqlite`。 |
| PostgreSQL | `POSTGRES_DSN` | PostgreSQL DSN。 |
| PostgreSQL | `POSTGRES_MAX_OPEN_CONNS` | 最大打开连接数。 |
| PostgreSQL | `POSTGRES_MAX_IDLE_CONNS` | 最大空闲连接数。 |
| PostgreSQL | `POSTGRES_CONN_MAX_LIFETIME_MINUTES` | 连接最长生命周期。 |
| PostgreSQL | `POSTGRES_CONN_MAX_IDLE_TIME_MINUTES` | 连接最长空闲时间。 |
| SQLite | `SQLITE_PATH` | 数据库文件路径。 |
| SQLite | `SQLITE_DSN` | 完整 DSN；设置后优先于路径拼装。 |
| SQLite | `SQLITE_MAX_OPEN_CONNS` | 最大打开连接数，默认 `1`。 |
| SQLite | `SQLITE_BUSY_TIMEOUT_MS` | busy timeout。 |
| SQLite | `SQLITE_CACHE_SIZE_KB` | page cache 大小。 |
| SQLite | `SQLITE_MMAP_SIZE_BYTES` | mmap 大小。 |
| SQLite | `SQLITE_SYNCHRONOUS` | 同步模式：`OFF`、`NORMAL`、`FULL`、`EXTRA`。 |
| SQLite | `SQLITE_TEMP_STORE` | 临时存储：`DEFAULT`、`FILE`、`MEMORY`。 |
| 缓存 | `CACHE_DRIVER` | `redis` 或 `memory`；`memory` 仅适用于单进程。 |
| Redis | `REDIS_ADDR` | Redis 地址。 |
| Redis | `REDIS_USERNAME` | Redis ACL 用户名；使用仅密码或默认用户 Redis 时留空。 |
| Redis | `REDIS_PASSWORD` | Redis 密码。 |
| Redis | `REDIS_DB` | Redis DB 编号。 |
| Redis | `REDIS_TLS_ENABLED` | 启用 Redis TLS 连接，例如 Upstash Redis。 |
| Redis | `REDIS_TLS_INSECURE_SKIP_VERIFY` | 跳过 Redis TLS 证书校验；除非非标准端点确实要求，否则保持 `false`。 |
| 存储 | `STORAGE_BACKEND` | `local` 或 `s3`。 |
| 本地存储 | `STORAGE_ROOT_DIR` | 本地文件存储目录。 |
| S3 存储 | `STORAGE_S3_ENDPOINT` | S3 兼容服务 endpoint。 |
| S3 存储 | `STORAGE_S3_PUBLIC_BASE_URL` | 签发媒体直链用的对外地址（如边缘加速域名）；留空则沿用 endpoint。 |
| S3 存储 | `STORAGE_S3_REGION` | S3 region；使用 S3 时必填。 |
| S3 存储 | `STORAGE_S3_BUCKET` | S3 bucket；使用 S3 时必填。 |
| S3 存储 | `STORAGE_S3_PREFIX` | S3 对象前缀。 |
| S3 存储 | `STORAGE_S3_ACCESS_KEY_ID` | S3 Access Key ID。 |
| S3 存储 | `STORAGE_S3_SECRET_ACCESS_KEY` | S3 Secret Access Key。 |
| S3 存储 | `STORAGE_S3_FORCE_PATH_STYLE` | 是否使用 path-style 访问。 |
| GeoIP | `GEOIP_PROVIDER` | `none`、`ipwhois`、`ipinfo` 或 `mmdb`。 |
| GeoIP | `GEOIP_BASE_URL` | GeoIP HTTP 服务地址，默认 `https://ipwho.is`。 |
| GeoIP | `GEOIP_TOKEN` | GeoIP 服务 Token。 |
| GeoIP | `GEOIP_TIMEOUT_MS` | GeoIP 请求超时。 |
| GeoIP | `GEOIP_DATABASE_URL` | MMDB 下载地址。 |
| GeoIP | `GEOIP_DATABASE_PATH` | MMDB 本地路径。 |
| GeoIP | `GEOIP_DATABASE_MAX_BYTES` | MMDB 最大下载字节数。 |
| GeoIP | `GEOIP_REFRESH_INTERVAL_HOURS` | MMDB 刷新间隔。 |
| OpenTelemetry | `OTEL_ENABLED` | 是否启用 Trace；未显式设置时，配置 endpoint 会自动启用。 |
| OpenTelemetry | `OTEL_EXPORTER_OTLP_ENDPOINT` | OTLP Collector 地址。 |
| OpenTelemetry | `OTEL_EXPORTER_OTLP_HEADERS` | OTLP 请求头，格式为 `key=value,key2=value2`。 |
| OpenTelemetry | `OTEL_EXPORTER_OTLP_INSECURE` | 是否使用明文传输。 |
| OpenTelemetry | `OTEL_EXPORTER_OTLP_PROTOCOL` | OTLP exporter 协议：`grpc`、`http` 或 `http/protobuf`；默认 `grpc`。 |
| OpenTelemetry | `OTEL_TRACES_SAMPLER_ARG` / `OTEL_SAMPLING_RATE` | Trace 采样率，范围 `0~1`；`OTEL_TRACES_SAMPLER_ARG` 优先。 |

认证、注册、会话配置、模型参数策略、文件处理、RAG、Embedding、MCP、计费、支付和公告等运行时业务配置不属于静态 YAML 配置，默认值由后端种子初始化，并在后台管理中维护。

生产环境启用 SSRF 防护后，管理员保存的模型、MCP、Embedding、OIDC/OAuth2 和自定义 Turnstile endpoint 均按精确 origin（协议、主机和端口）获得局部授权，不需要加入全局白名单。模型、MCP 与 Embedding 保留标准重定向兼容性：跨 origin 的公网目标可以继续访问，跨 origin 的私网目标必须命中 `SSRF_ALLOWED_HOSTS` 或 `SSRF_ALLOWED_CIDRS`；OIDC/OAuth2 与 Turnstile 继续维持更严格的身份边界。模型生成的图片或视频由后端下载、校验并转存：私网制品 URL 只有与本次选中的模型 endpoint 同 origin 时才继承该局部信任；跨 origin 的公网制品仍按严格公网策略下载，跨 origin 的私网制品会被拦截。全局白名单也继续用于无法绑定管理员保存 endpoint 的部署级集成，例如部分 GeoIP 或提取服务部署。链路本地、组播、未指定地址和已知云元数据目标始终禁止。白名单配置不合法会阻止后端启动；全局白名单修改后需重启生效。

出站请求遵守标准代理环境变量 `HTTP_PROXY`、`HTTPS_PROXY` 和 `NO_PROXY`，开启 SSRF 防护时同样生效。代理地址本身视为部署方授权；选择代理前仍会按 SSRF 策略校验目标 URL，元数据地址等禁止目标照样拒绝；不走代理的请求（命中 `NO_PROXY` 或回环地址）仍走完整的 DNS 校验拨号流程。请求经代理发出时，目标域名由代理解析；交给代理前，后端会拒绝 `127.1`、`2130706433` 这类数字主机名，并在本地预解析一次域名，任一解析结果被策略禁止即拒绝，本地解析失败则交由代理处理。这无法防御代理侧的 DNS rebinding，DNS 层面的出口控制仍由部署方的代理负责。`config.yaml` 中没有代理配置项，代理地址与凭据只放在部署环境变量里。Go 不读取 `ALL_PROXY`，使用 SOCKS 代理时请把 `HTTP_PROXY` 和 `HTTPS_PROXY` 设为 `socks5://` 地址；只设置了 `ALL_PROXY` 时，后端启动会记录 `outbound_proxy_ignored` 告警并直连。修改代理环境变量需要重启后端。

### Web、App 与桌面端 OAuth 回调

第三方登录要求 `PUBLIC_API_BASE_URL` 为外部可访问的 API 地址。每个 OIDC/OAuth2 身份源只需登记后台身份源弹窗展示的这一个服务器回调：

```text
<PUBLIC_API_BASE_URL>/api/v1/auth/providers/<provider-slug>/callback
```

Web、App 与桌面端的登录、注册和账号身份绑定都走这一个回调。外部身份源的授权码和 Client Secret 始终留在用户自己的服务器；公共客户端只会收到一个短时、单次使用并绑定 PKCE verifier 的 DEEIX 授权码。未配置 `PUBLIC_API_BASE_URL` 时第三方登录不可用，管理后台会给出提示。

## 功能指南

- [用户指南](https://deeix.com/zh/docs/deeix-chat/new-chat)
- [管理指南](https://deeix.com/zh/docs/deeix-chat/admin-accounts)
- [进阶指南](https://deeix.com/zh/docs/deeix-chat/advanced-capabilities-passthrough-tools)

### 会话系统提示词

- 全局默认值在管理后台的会话配置中维护（`chat.default_system_prompt`，上限 20,000 字符）。新建会话在创建时复制该值作为会话快照，之后修改全局默认不会改写已有会话。
- 在对话头部菜单中选择“系统提示词”，可查看或编辑当前会话的提示词；留空表示回退到全局默认。保存后下一轮请求立即生效，刷新页面不丢失。
- 接口：`PATCH /api/v1/conversations/:id/system-prompt`，请求体 `{"systemPrompt": "..."}`，Bearer 鉴权。服务端会 trim 并按 20,000 字符上限校验，只写会话自身的 `system_prompt` 字段，不会作为其他角色消息注入。
- 非空会话提示词替换分层提示词中的平台层；模型、项目、格式与 UI 组件层保持原有优先级。

### 工作区文件交付

普通会话中的 Agent 文件工具作用于该会话工作区。交付文件无需打开项目文件管理器即可下载：

| 接口 | 鉴权 | 用途 |
| --- | --- | --- |
| `GET /api/v1/conversations/:id/workspace/download?path=<相对路径>` | Bearer | 按工作区相对路径下载单个文件。 |
| `GET /api/v1/conversations/:id/workspace/archive?path=<文件或目录>&path=<...>` | Bearer | 流式下载所选文件与目录的 ZIP；省略 `path` 表示整个工作区。 |
| `GET /api/v1/workspace-downloads/signed?conversation_id=...&mode=file\|archive&path=...&user_id=...&expires=...&signature=...` | 签名链接 | 会话绑定、HMAC 签名下载；过期时间按整点对齐，实际有效期约 1—2 小时，过期、篡改或换会话返回 401。 |

- 路径归一化后只与数据库工作区记录匹配，服务端不会用客户端路径解析文件系统，`..` 与绝对路径均被拒绝；文件不存在或已删除返回 404，归档超过上限返回 413。
- 目录按路径前缀递归。ZIP 沿用现有上限：2,000 个文件、单文件 20 MiB、合计 200 MiB。
- Agent 工具 `project_deliver_files` 只返回文件元数据与签名链接，不把文件字节读入模型上下文；项目会话拒绝该工具，固定版本交付继续使用 `project_create_archive`。聊天为每个文件渲染下载卡片，目录或多文件额外提供“打包下载”，回复文本同时包含可复制链接。
- 逐文件链接受小载荷预算限制，超出时返回整包 ZIP 链接与前几个文件；配置 `PUBLIC_API_BASE_URL` 时下载链接为绝对地址，否则相对于 API origin。
- 文件名使用 RFC 5987（`filename*=UTF-8''...`）编码，中文文件名可正常下载。

## 安全说明

- 用户密码使用 bcrypt 哈希存储。
- 生产模式会拒绝不安全的默认密钥、过短的加密密钥、通配 CORS 和非 HTTPS 公开地址。
- Refresh Token 和恢复类凭证只存储哈希。
- 上游 API Key、用户自带的服务商 Key、SSO Client Secret、MCP 鉴权 Token、敏感系统设置和 TOTP Secret 使用 `DATA_ENCRYPTION_KEY` 通过 AES-256-GCM 加密。服务器调用服务商时必须解密，因此同时持有数据库与 `DATA_ENCRYPTION_KEY` 的人可以读取这些数据。
- 更换 `DATA_ENCRYPTION_KEY` 时，设置新值、把旧值移到 `DATA_ENCRYPTION_KEYS_PREVIOUS` 并重启。服务会在后台用新密钥重新加密已存数据，不再依赖旧密钥时记录 `data_encryption_key_rotation_completed`，此时移除 `DATA_ENCRYPTION_KEYS_PREVIOUS` 并再次重启即可。如果记录的是 `data_encryption_key_rotation_incomplete`，请保留旧密钥并按日志列出的原因处理。直接替换密钥会让所有已存密文无法解密。服务启动时还会在密钥为内置默认值或示例占位值时告警。
- Access Token 为短期令牌并保存在前端内存中；Refresh Token 由后端写入 HttpOnly Cookie。
- 用户输入的模型参数会在请求上游前经过白名单/黑名单过滤。模型名、消息、工具、系统提示词、请求头和 previous response 标识等系统链路字段不允许被用户 options 覆盖。

## 文档入口

- [快速开始](https://deeix.com/zh/docs/deeix-chat/quickstart)
- [配置说明](https://deeix.com/zh/docs/deeix-chat/configuration)
- [用户指南](https://deeix.com/zh/docs/deeix-chat/new-chat)
- [管理指南](https://deeix.com/zh/docs/deeix-chat/admin-accounts)
- [进阶指南](https://deeix.com/zh/docs/deeix-chat/advanced-capabilities-passthrough-tools)
- 后端说明：[backend/README.md](./backend/README.md)
- Agent 设计决策：[agent-design-decisions.md](./docs/agent-design-decisions.md)
- Agent 架构目标与进度：[ADR 0011](./docs/adr/0011-agent-project-development-loop.md)
- Agent 执行镜像与运维：[agent-runtime-images.md](./docs/agent-runtime-images.md)
- API 文档索引：[backend/docs/README.md](./backend/docs/README.md)
- 前端说明：[apps/web/README.md](./apps/web/README.md)
- API 契约包：[packages/api-contract/README.md](./packages/api-contract/README.md)
- 贡献指南：[CONTRIBUTING.md](./.github/CONTRIBUTING.md)
- 安全策略：[SECURITY.md](./.github/SECURITY.md)
- Swagger UI（仅开发环境）：`http://localhost:8080/swagger/index.html`

## 鸣谢

DEEIX Chat 基于开源生态构建，感谢所有 AI 工具生态中的维护者和社区。

- [Next.js](https://nextjs.org)
- [Go](https://go.dev)
- [LINUX DO](https://linux.do)

## 联系&交流

- 官网：[deeix.com](https://deeix.com/)
- 博客：[blog.cheny.me](https://blog.cheny.me/)
- 邮箱：[support@deeix.com](mailto:support@deeix.com)
- Telegram：[t.me/deeix_chat](https://t.me/deeix_chat)
- 推特 / X：[@DEEIX_AI](https://x.com/DEEIX_AI)

## 开源协议

DEEIX Chat 使用 [Apache License 2.0](./LICENSE) 授权。
