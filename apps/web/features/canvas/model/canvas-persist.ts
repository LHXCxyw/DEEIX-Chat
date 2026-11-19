import type { ConversationOptions } from "@/shared/api/conversation-types";
import type {
  CanvasBookmark,
  CanvasDecoration,
  CanvasMediaType,
  CanvasGenerationMeta,
  CanvasNodeReference,
  CanvasOperation,
  CanvasPointerMode,
  CanvasVersion,
  GenerateGraphNode,
  GraphEdge,
  GraphInputPort,
  GraphNode,
  GraphNodeKind,
  ImageGraphNode,
  MediaGraphNode,
  OutputGraphNode,
  OutputPendingRetry,
  PersistedCanvasNode,
  PersistedCanvasPage,
  PersistedCanvasState,
  PersistedGraphEdge,
  PersistedGraphNode,
  PromptGraphNode,
  TimelineGraphNode,
  TimelineSegment,
  TimelineTrackDef,
} from "./canvas-types.ts";
import { CANVAS_LEGACY_STORAGE_KEY, CANVAS_MAX_SCALE, CANVAS_MIN_SCALE, CANVAS_STORAGE_KEY } from "./canvas-types.ts";

// ---------------------------------------------------------------------------
// 序列化：运行时图节点 -> 持久化结构（剥离 objectURL 等运行时字段）
// ---------------------------------------------------------------------------
export function toPersistedGraphNodes(nodes: ReadonlyArray<GraphNode>): PersistedGraphNode[] {
  // biome-ignore lint/suspicious/useIterableCallbackReturn: switch 按 kind 穷尽所有节点类型
  return nodes.map((node): PersistedGraphNode => {
    const meta = { id: node.id, kind: node.kind, x: node.x, y: node.y, createdAt: node.createdAt, locked: node.locked, groupID: node.groupID ?? null, frameID: node.frameID ?? null, zIndex: node.zIndex };
    switch (node.kind) {
      case "prompt":
        return { ...meta, kind: "prompt", text: node.text };
      case "image":
        return {
          ...meta, kind: "image", reference: node.reference, imageWidth: node.imageWidth,
          imageHeight: node.imageHeight, generation: node.generation,
        };
      case "generate":
        return {
          ...meta, kind: "generate", mediaType: node.mediaType ?? "image", model: node.model, options: node.options,
          displayName: node.displayName,
          resultCount: node.resultCount, operation: node.operation, maskReference: node.maskReference ?? null,
          stream: node.stream,
          modelScope: node.modelScope === "user" ? "user" : "platform", userModelID: node.userModelID,
          prompt: node.prompt, promptAssets: node.promptAssets,
          errorMessage: node.errorMessage, errorDetail: node.errorDetail,
          conversationID: node.conversationID, runID: node.runID,
        };
      case "output":
        return {
          ...meta, kind: "output", mediaType: node.mediaType, status: node.status, fileID: node.fileID,
          fileName: node.fileName, mimeType: node.mimeType, sizeBytes: node.sizeBytes, prompt: node.prompt,
          model: node.model, sourceGenerateID: node.sourceGenerateID ?? null,
          generation: node.generation, errorMessage: node.errorMessage,
          errorDetail: node.errorDetail, completedAt: node.completedAt, durationMs: node.durationMs,
          durationSeconds: node.durationSeconds, pendingRetry: node.pendingRetry,
          // 运行中任务的恢复引用（仅运行期间存在）；状态文案/进度/预览为瞬态字段不落盘
          conversationID: node.conversationID, runID: node.runID,
        };
      case "media":
        return { ...meta, kind: "media", mediaKind: node.mediaKind, reference: node.reference, generation: node.generation };
      case "timeline":
        return { ...meta, kind: "timeline", segments: node.segments, tracks: node.tracks, mutedTracks: node.mutedTracks };
    }
  });
}

export function toPersistedEdges(edges: ReadonlyArray<GraphEdge>): PersistedGraphEdge[] {
  return edges.map((edge) => ({ ...edge }));
}

export function stringifyCanvasState(state: PersistedCanvasState): string { return JSON.stringify(state); }
export function saveCanvasState(state: PersistedCanvasState): void { if (typeof window !== "undefined") try { localStorage.setItem(CANVAS_STORAGE_KEY, stringifyCanvasState(state)); } catch {} }

// ---------------------------------------------------------------------------
// 解析辅助
// ---------------------------------------------------------------------------
function obj(value: unknown): Record<string, unknown> | null { return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null; }
function text(value: unknown, fallback = ""): string { return typeof value === "string" ? value : fallback; }
function finite(value: unknown, fallback = 0): number { return typeof value === "number" && Number.isFinite(value) ? value : fallback; }
function identifier(value: unknown): string { return text(value) || `canvas-${Date.now()}-${Math.random().toString(16).slice(2)}`; }
function viewport(value: unknown) { const v = obj(value); return { x: finite(v?.x), y: finite(v?.y), scale: clampViewportScale(finite(v?.scale, 1), CANVAS_MIN_SCALE, CANVAS_MAX_SCALE) }; }
function reference(value: unknown): CanvasNodeReference | null { const v = obj(value); return v && text(v.fileID) ? { fileID: text(v.fileID), fileName: text(v.fileName), mimeType: text(v.mimeType), sizeBytes: finite(v.sizeBytes) } : null; }
function options(value: unknown): ConversationOptions | undefined { return obj(value) as ConversationOptions | null ?? undefined; }
function operationOf(value: unknown): CanvasOperation { return value === "edit" || value === "inpaint" || value === "outpaint" || value === "crop" ? value : "generate"; }
function mediaTypeOf(value: unknown): CanvasMediaType | undefined { return value === "video" ? "video" : value === "image" ? "image" : undefined; }
// 生成参数快照：整块为空（旧数据）时返回 undefined，避免给普通素材节点伪造元数据
function generationMetaOf(value: unknown): CanvasGenerationMeta | undefined {
  const v = obj(value);
  if (!v) return undefined;
  const meta: CanvasGenerationMeta = {
    prompt: text(v.prompt) || undefined,
    model: text(v.model) || undefined,
    modelScope: v.modelScope === "user" ? "user" : v.modelScope === "platform" ? "platform" : undefined,
    userModelID: finite(v.userModelID) || undefined,
    options: options(v.options),
    resultCount: finite(v.resultCount) || undefined,
    mediaType: mediaTypeOf(v.mediaType),
    operation: v.operation === undefined ? undefined : operationOf(v.operation),
    createdAt: finite(v.createdAt) || undefined,
    sourceGenerateID: text(v.sourceGenerateID) || null,
  };
  const hasContent = Boolean(meta.prompt || meta.model || meta.options || meta.resultCount || meta.mediaType || meta.createdAt);
  return hasContent ? meta : undefined;
}

// 保存待重试引用：校验 mediaType / runID / index 结构，非法数据按无引用处理
function pendingRetryOf(value: unknown): OutputPendingRetry | undefined {
  const v = obj(value);
  const mediaType = mediaTypeOf(v?.mediaType);
  const runID = text(v?.runID);
  const index = finite(v?.index, -1);
  return v && mediaType && runID && index >= 0 ? { mediaType, runID, index } : undefined;
}
function metaOf(v: Record<string, unknown>) {
  return { id: identifier(v.id), x: finite(v.x), y: finite(v.y), createdAt: finite(v.createdAt, Date.now()), locked: v.locked === true, groupID: text(v.groupID) || null, frameID: text(v.frameID) || null, zIndex: finite(v.zIndex) };
}

// 解析单个图节点；非法数据返回 null
export function graphNode(value: unknown): PersistedGraphNode | null {
  const v = obj(value);
  if (!v) return null;
  const kind = v.kind;
  const meta = metaOf(v);
  if (kind === "prompt") {
    return { ...meta, kind: "prompt", text: text(v.text) };
  }
  if (kind === "image") {
    return {
      ...meta, kind: "image", reference: reference(v.reference),
      imageWidth: finite(v.imageWidth) || undefined, imageHeight: finite(v.imageHeight) || undefined,
      generation: generationMetaOf(v.generation),
    };
  }
  if (kind === "generate") {
    return {
      ...meta, kind: "generate", mediaType: mediaTypeOf(v.mediaType), model: text(v.model) || null,
      options: options(v.options) ?? {},
      resultCount: Math.min(4, Math.max(1, Math.round(finite(v.resultCount, 1)))),
      operation: operationOf(v.operation), maskReference: reference(v.maskReference),
      modelScope: v.modelScope === "user" ? "user" as const : "platform" as const,
      userModelID: finite(v.userModelID) || undefined,
      prompt: text(v.prompt) || undefined,
      promptAssets: Array.isArray(v.promptAssets)
        ? v.promptAssets.flatMap((item) => { const parsed = reference(item); return parsed ? [parsed] : []; })
        : undefined,
      errorMessage: text(v.errorMessage) || undefined, errorDetail: text(v.errorDetail) || undefined,
      conversationID: text(v.conversationID) || undefined, runID: text(v.runID) || undefined,
    };
  }
  if (kind === "output") {
    // running 为运行中任务的合法持久化状态：恢复时若无任务引用则降级为空节点
    const status = v.status === "running"
      ? "running"
      : v.status === "done" && text(v.fileID) ? "done" : v.status === "error" ? "error" : "empty";
    return {
      ...meta, kind: "output", mediaType: mediaTypeOf(v.mediaType), status,
      fileID: text(v.fileID) || undefined, fileName: text(v.fileName) || undefined,
      mimeType: text(v.mimeType) || undefined, sizeBytes: finite(v.sizeBytes) || undefined,
      prompt: text(v.prompt) || undefined, model: text(v.model) || undefined,
      sourceGenerateID: text(v.sourceGenerateID) || null, generation: generationMetaOf(v.generation),
      errorMessage: text(v.errorMessage) || undefined, errorDetail: text(v.errorDetail) || undefined,
      completedAt: finite(v.completedAt) || undefined, durationMs: finite(v.durationMs) || undefined,
      durationSeconds: finite(v.durationSeconds) || undefined,
      pendingRetry: pendingRetryOf(v.pendingRetry),
      // 运行引用必须原样读回：缺失会被 restoreGraphNodes 判为不可恢复，把运行中的输出节点降级为空节点
      conversationID: text(v.conversationID) || undefined, runID: text(v.runID) || undefined,
    };
  }
  if (kind === "media") {
    return {
      ...meta, kind: "media",
      mediaKind: v.mediaKind === "audio" ? "audio" as const : "video" as const,
      reference: reference(v.reference),
    };
  }
  if (kind === "timeline") {
    const segments = Array.isArray(v.segments)
      ? v.segments.flatMap((item): TimelineSegment[] => {
          const segment = obj(item);
          const sourceNodeID = text(segment?.sourceNodeID);
          if (!segment || !sourceNodeID) {
            return [];
          }
          return [{
            id: identifier(segment.id),
            sourceNodeID,
            track: typeof segment.track === "string" && segment.track.trim()
              ? segment.track.trim()
              : "video",
            start: Math.max(0, finite(segment.start)),
            end: Math.max(0, finite(segment.end)),
            timelineStart: segment.timelineStart === undefined || segment.timelineStart === null
              ? undefined
              : Math.max(0, finite(segment.timelineStart)),
          }];
        })
      : [];
    const tracks = Array.isArray(v.tracks)
      ? v.tracks.flatMap((item): TimelineTrackDef[] => {
          const track = obj(item);
          const id = text(track?.id);
          if (!track || !id) {
            return [];
          }
          return [{ id, kind: track.kind === "audio" ? "audio" : "video" }];
        })
      : undefined;
    const muted = obj(v.mutedTracks);
    const mutedTracks = muted
      ? Object.fromEntries(
          Object.entries(muted).map(([key, value]) => [key, value === true]),
        )
      : undefined;
    return { ...meta, kind: "timeline", segments, tracks, mutedTracks };
  }
  return null;
}

export function graphEdge(value: unknown, validNodeIDs: ReadonlySet<string>): PersistedGraphEdge | null {
  const v = obj(value);
  if (!v) return null;
  const fromNodeID = text(v.fromNodeID);
  const toNodeID = text(v.toNodeID);
  const toPort = v.toPort;
  if (!fromNodeID || !toNodeID || !validNodeIDs.has(fromNodeID) || !validNodeIDs.has(toNodeID)) return null;
  if (toPort !== "prompt" && toPort !== "image" && toPort !== "video" && toPort !== "audio" && toPort !== "result") return null;
  return { id: identifier(v.id), fromNodeID, toNodeID, toPort: toPort as GraphInputPort, createdAt: finite(v.createdAt, Date.now()) };
}

function graphNodesOf(value: unknown): PersistedGraphNode[] {
  return Array.isArray(value) ? value.flatMap((item) => { const parsed = graphNode(item); return parsed ? [parsed] : []; }) : [];
}

function edgesOf(value: unknown, validNodeIDs: ReadonlySet<string>): PersistedGraphEdge[] {
  return Array.isArray(value) ? value.flatMap((item) => { const parsed = graphEdge(item, validNodeIDs); return parsed ? [parsed] : []; }) : [];
}

// ---------------------------------------------------------------------------
// v3 -> v4 迁移：旧图像卡片映射为输出节点（保留图像与元数据）
// ---------------------------------------------------------------------------
export function legacyNodeToGraphNodes(item: PersistedCanvasNode): PersistedGraphNode[] {
  const meta = { id: item.id, x: item.x, y: item.y, createdAt: item.createdAt, locked: item.locked, groupID: item.groupID ?? null, frameID: item.frameID ?? null, zIndex: item.zIndex };
  const output: PersistedGraphNode = item.status === "done" && item.fileID
    ? {
      ...meta, kind: "output" as const, status: "done" as const,
      fileID: item.fileID, fileName: item.fileName || "image.png", mimeType: item.mimeType || "image/png",
      sizeBytes: item.sizeBytes || 0, prompt: item.prompt, model: item.model,
      completedAt: item.completedAt, durationMs: item.durationMs,
    }
    : {
      ...meta, kind: "output" as const, status: "error" as const,
      prompt: item.prompt, model: item.model,
      errorMessage: item.errorMessage || "生成任务已中断，请重试", errorDetail: item.errorDetail,
      completedAt: item.completedAt, durationMs: item.durationMs,
    };
  // 旧节点的提示词与参考图降级保留：提示词存入输出节点元数据，参考图附在输出节点上不再派生新节点
  return [output];
}

function legacyNode(value: unknown): PersistedCanvasNode | null {
  const v = obj(value); if (!v || !text(v.id) || !Number.isFinite(v.x) || !Number.isFinite(v.y) || typeof v.prompt !== "string" || typeof v.model !== "string") return null;
  const status = v.status === "error" ? "error" : v.status === "pending" || v.status === "streaming" ? v.status : "done";
  if (status === "done" && !text(v.fileID)) return null;
  const references = Array.isArray(v.references) ? v.references.flatMap((x) => { const item = reference(x); return item ? [item] : []; }) : [];
  const legacyReference = reference(v.reference);
  return { id: text(v.id), x: finite(v.x), y: finite(v.y), prompt: text(v.prompt), model: text(v.model), createdAt: finite(v.createdAt, Date.now()), status, parentID: text(v.parentID) || null, reference: legacyReference, references: references.length ? references : legacyReference ? [legacyReference] : [], maskReference: reference(v.maskReference), options: options(v.options), operation: operationOf(v.operation), batchID: text(v.batchID) || undefined, version: finite(v.version, 1), completedAt: finite(v.completedAt) || undefined, durationMs: finite(v.durationMs) || undefined, fileID: text(v.fileID) || undefined, fileName: text(v.fileName), mimeType: text(v.mimeType, "image/png"), sizeBytes: finite(v.sizeBytes), errorMessage: text(v.errorMessage), errorDetail: text(v.errorDetail) || undefined, locked: v.locked === true, groupID: text(v.groupID) || null, frameID: text(v.frameID) || null, zIndex: finite(v.zIndex) };
}

// 兼容读取迁移函数（v2/v3 数据解析后统一走 legacyNodeToGraphNodes）
export function toPersistedNodes(nodes: PersistedCanvasNode[]): PersistedCanvasNode[] { return nodes; }
export function legacyGraphNodesOf(value: unknown): PersistedGraphNode[] {
  return Array.isArray(value)
    ? value.flatMap((item) => { const legacy = legacyNode(item); return legacy ? legacyNodeToGraphNodes(legacy) : []; })
    : [];
}

// 旧版分区（section）装饰已移除：读取时直接丢弃，不再进入画布
function decoration(value: unknown): CanvasDecoration | null { const v = obj(value); const kind = v?.kind; if (!v || (kind !== "frame" && kind !== "note")) return null; return { id: identifier(v.id), kind, x: finite(v.x), y: finite(v.y), width: Math.max(120, finite(v.width, 320)), height: Math.max(80, finite(v.height, 200)), title: text(v.title), text: text(v.text), color: text(v.color, "indigo"), createdAt: finite(v.createdAt, Date.now()), collapsed: v.collapsed === true, locked: v.locked === true, groupID: text(v.groupID) || null, frameID: text(v.frameID) || null, zIndex: finite(v.zIndex, kind === "note" ? 10 : -10) }; }
function bookmark(value: unknown): CanvasBookmark | null { const v = obj(value); return v ? { id: identifier(v.id), name: text(v.name, "Bookmark"), viewport: viewport(v.viewport), createdAt: finite(v.createdAt, Date.now()) } : null; }

function page(value: unknown, index: number): PersistedCanvasPage | null {
  const v = obj(value); if (!v) return null;
  // v4 页面优先读取 graphNodes；否则从旧版 nodes 迁移
  const migratedGraphNodes = graphNodesOf(v.graphNodes);
  const fromLegacy = migratedGraphNodes.length > 0 || v.graphNodes !== undefined ? migratedGraphNodes : legacyGraphNodesOf(v.nodes);
  const nodeIDs = new Set(fromLegacy.map((node) => node.id));
  const legacyNodes = migratedGraphNodes.length > 0 ? [] : Array.isArray(v.nodes) ? v.nodes.flatMap((x) => { const n = legacyNode(x); return n ? [n] : []; }) : [];
  return {
    id: identifier(v.id), name: text(v.name, `Canvas ${index + 1}`), viewport: viewport(v.viewport),
    nodes: legacyNodes, graphNodes: fromLegacy, edges: edgesOf(v.edges, nodeIDs),
    decorations: Array.isArray(v.decorations) ? v.decorations.flatMap((x) => { const d = decoration(x); return d ? [d] : []; }) : [],
    bookmarks: Array.isArray(v.bookmarks) ? v.bookmarks.flatMap((x) => { const b = bookmark(x); return b ? [b] : []; }) : [],
    createdAt: finite(v.createdAt, Date.now()), updatedAt: finite(v.updatedAt, Date.now()),
  };
}
function version(value: unknown): CanvasVersion | null { const v = obj(value); if (!v || !Array.isArray(v.canvases)) return null; const canvases = v.canvases.flatMap((x, i) => { const p = page(x, i); return p ? [p] : []; }); return canvases.length ? { id: identifier(v.id), name: text(v.name, "Snapshot"), createdAt: finite(v.createdAt, Date.now()), activeCanvasID: text(v.activeCanvasID, canvases[0].id), canvases } : null; }
function imageOptions(value: unknown): Record<string, ConversationOptions> { const v = obj(value); return v ? Object.fromEntries(Object.entries(v).flatMap(([k, x]) => { const o = options(x); return o ? [[k, o]] : []; })) : {}; }

export function parseCanvasState(raw: string): PersistedCanvasState | null {
  try {
    const v = obj(JSON.parse(raw)); if (!v) return null;
    const pointerMode: CanvasPointerMode = v.pointerMode === "select" ? "select" : "pan";
    let canvases = Array.isArray(v.canvases) ? v.canvases.flatMap((x, i) => { const p = page(x, i); return p ? [p] : []; }) : [];
    if (!canvases.length) {
      const legacyNodes = Array.isArray(v.nodes) ? v.nodes.flatMap((x) => { const n = legacyNode(x); return n ? [n] : []; }) : [];
      const migratedNodes = v.nodes !== undefined ? legacyGraphNodesOf(v.nodes) : graphNodesOf(v.graphNodes);
      const nodeIDs = new Set(migratedNodes.map((node) => node.id));
      canvases = [{
        id: "canvas-main", name: "Canvas 1", viewport: viewport(v.viewport),
        nodes: legacyNodes, graphNodes: migratedNodes, edges: edgesOf(v.edges, nodeIDs),
        decorations: Array.isArray(v.decorations) ? v.decorations.flatMap((x) => { const d = decoration(x); return d ? [d] : []; }) : [],
        bookmarks: [], createdAt: Date.now(), updatedAt: Date.now(),
      }];
    }
    const activeCanvasID = canvases.some((x) => x.id === v.activeCanvasID) ? text(v.activeCanvasID) : canvases[0].id;
    const active = canvases.find((x) => x.id === activeCanvasID) ?? canvases[0];
    const viewMode = v.viewMode === "chat" ? "chat" as const : v.viewMode === "graph" ? "graph" as const : undefined;
    return {
      version: 4, projectName: text(v.projectName, "Untitled project"), activeCanvasID, canvases,
      versions: Array.isArray(v.versions) ? v.versions.flatMap((x) => { const item = version(x); return item ? [item] : []; }).slice(0, 20) : [],
      conversationID: null, selectedModelName: text(v.selectedModelName) || null,
      selectedVideoModelName: text(v.selectedVideoModelName) || null,
      selectedModelKey: text(v.selectedModelKey) || null,
      selectedVideoModelKey: text(v.selectedVideoModelKey) || null, pointerMode,
      viewMode,
      viewport: active.viewport, nodes: active.nodes, graphNodes: active.graphNodes ?? [], edges: active.edges ?? [],
      decorations: active.decorations, bookmarks: active.bookmarks, imageOptions: imageOptions(v.imageOptions),
    };
  } catch { return null; }
}
export function loadCanvasState(): PersistedCanvasState | null {
  if (typeof window === "undefined") return null;
  try {
    const raw = localStorage.getItem(CANVAS_STORAGE_KEY) ?? localStorage.getItem(CANVAS_LEGACY_STORAGE_KEY);
    return raw ? parseCanvasState(raw) : null;
  } catch { return null; }
}
export function clearCanvasState(): void {
  if (typeof window !== "undefined") try { localStorage.removeItem(CANVAS_STORAGE_KEY); localStorage.removeItem(CANVAS_LEGACY_STORAGE_KEY); localStorage.removeItem("deeix_canvas_state_v2"); } catch {}
}
export function clampViewportScale(scale: number, min: number, max: number): number { const safeScale = Number.isFinite(scale) ? scale : 1; return Math.min(max, Math.max(min, safeScale)); }
export function zoomViewportAt(current: { x: number; y: number; scale: number }, pivot: { x: number; y: number }, nextScale: number, min = 0.2, max = 4) {
  const currentScale = clampViewportScale(current.scale, min, max);
  const scale = clampViewportScale(nextScale, min, max);
  const canvasX = (pivot.x - current.x) / currentScale;
  const canvasY = (pivot.y - current.y) / currentScale;
  return { x: pivot.x - canvasX * scale, y: pivot.y - canvasY * scale, scale };
}

// 运行时图节点构建（store 恢复时使用）
export function restoreGraphNodes(items: ReadonlyArray<PersistedGraphNode>): GraphNode[] {
  // biome-ignore lint/suspicious/useIterableCallbackReturn: switch 按 kind 穷尽所有节点类型
  return items.map((item): GraphNode => {
    const meta = { id: item.id, x: item.x, y: item.y, createdAt: item.createdAt, locked: item.locked, groupID: item.groupID ?? null, frameID: item.frameID ?? null, zIndex: item.zIndex };
    switch (item.kind) {
      case "prompt":
        return { ...meta, kind: "prompt", text: item.text } satisfies PromptGraphNode;
      case "image":
        return {
          ...meta, kind: "image", reference: item.reference, imageWidth: item.imageWidth,
          imageHeight: item.imageHeight, generation: item.generation,
        } satisfies ImageGraphNode;
      case "generate":
        return {
          ...meta, kind: "generate", mediaType: item.mediaType ?? "image", model: item.model, options: item.options ?? {},
          displayName: item.displayName,
          resultCount: item.resultCount, operation: item.operation, maskReference: item.maskReference ?? null,
          stream: item.stream,
          modelScope: item.modelScope === "user" ? "user" : "platform", userModelID: item.userModelID,
          prompt: item.prompt ?? "",
          promptAssets: item.promptAssets ?? [],
          // 运行中任务（持久化了会话与运行 ID 且无错误）恢复为待恢复态，由恢复引擎接管；
          // 错误节点保留运行 ID 供「重新查询」手动回查，其余节点回到空闲态
          runStatus: item.runID && item.conversationID && !item.errorMessage ? "pending" : "idle",
          conversationID: item.conversationID, runID: item.runID,
          errorMessage: item.errorMessage, errorDetail: item.errorDetail,
        } satisfies GenerateGraphNode;
      case "output":
        return {
          ...meta, kind: "output", mediaType: item.mediaType,
          // 运行中输出节点：有任务引用时保持 running 由恢复引擎接管，否则降级为空节点
          status: item.status === "running" && item.runID && item.conversationID ? "running" : item.status === "running" ? "empty" : item.status,
          fileID: item.fileID,
          fileName: item.fileName, mimeType: item.mimeType ?? (item.mediaType === "video" ? "video/mp4" : "image/png"),
          sizeBytes: item.sizeBytes, prompt: item.prompt, model: item.model,
          sourceGenerateID: item.sourceGenerateID ?? null, generation: item.generation,
          errorMessage: item.errorMessage,
          errorDetail: item.errorDetail, completedAt: item.completedAt, durationMs: item.durationMs,
          durationSeconds: item.durationSeconds, pendingRetry: item.pendingRetry,
          conversationID: item.conversationID, runID: item.runID,
        } satisfies OutputGraphNode;
      case "media":
        return {
          ...meta, kind: "media", mediaKind: item.mediaKind ?? "video", reference: item.reference,
          generation: item.generation,
        } satisfies MediaGraphNode;
      case "timeline":
        return { ...meta, kind: "timeline", segments: item.segments, tracks: item.tracks, mutedTracks: item.mutedTracks } satisfies TimelineGraphNode;
    }
  });
}

export function restoreEdges(items: ReadonlyArray<PersistedGraphEdge>, nodes: ReadonlyArray<GraphNode>): GraphEdge[] {
  const nodeIDs = new Set(nodes.map((node) => node.id));
  return items
    .filter((edge) => nodeIDs.has(edge.fromNodeID) && nodeIDs.has(edge.toNodeID))
    .map((edge) => ({ ...edge }));
}

export type { GraphNodeKind };
