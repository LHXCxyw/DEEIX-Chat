import type {
  BatchSetConversationProjectResponse,
  ContextArtifactResponse,
  BatchSetConversationProjectRequest as ContractBatchSetConversationProjectRequest,
  CreateConversationProjectRequest as ContractCreateConversationProjectRequest,
  CreateConversationRequest as ContractCreateConversationRequest,
  CreateConversationShareRequest as ContractCreateConversationShareRequest,
  MediaVideoExtensionRequest as ContractMediaVideoExtensionRequest,
  RenameConversationRequest as ContractRenameConversationRequest,
  ReorderConversationProjectsRequest as ContractReorderConversationProjectsRequest,
  RevokeConversationSharesRequest as ContractRevokeConversationSharesRequest,
  SendMessageRequest as ContractSendMessageRequest,
  TemporaryChatHistoryMessage as ContractTemporaryChatHistoryMessage,
  TemporaryChatMessageRequest as ContractTemporaryChatMessageRequest,
  SetConversationArchiveRequest as ContractSetConversationArchiveRequest,
  SetConversationProjectRequest as ContractSetConversationProjectRequest,
  SetConversationStarRequest as ContractSetConversationStarRequest,
  SetMessageFeedbackRequest as ContractSetMessageFeedbackRequest,
  MessageUIStateInputRequest as ContractMessageUIStateInputRequest,
  TemporaryChatUIStateRequest as ContractTemporaryChatUIStateRequest,
  UpdateConversationLabelsRequest as ContractUpdateConversationLabelsRequest,
  UpdateConversationProjectRequest as ContractUpdateConversationProjectRequest,
  UpdateMessageRequest as ContractUpdateMessageRequest,
  ConversationDefaultModelCandidateResponse,
  ConversationDeleteResponse,
  ConversationExportResponse,
  ConversationPreviewMessageResponse,
  ConversationProjectResponse,
  ConversationResponse,
  ConversationSearchPageResponse,
  ConversationSearchResultResponse,
  ConversationShareResponse,
  ConversationToolCallDetailResponse,
  MessageBillingCostResponse,
  MessageDeleteResponse,
  MessageFeedbackResponse,
  MessageUIStateResponse,
  MessageProcessTraceResponse,
  MessagePromptTraceBlockResponse,
  MessagePromptTraceResponse,
  MessagePromptTraceSourceResponse,
  MessageResponse,
  MessageTraceBlockResponse,
  MessageTraceEventResponse,
  ModelProbeDebugResponse,
  PublicSharedConversationResponse,
  PublicSharedMessageResponse,
  RevokeConversationSharesResponse,
  ConversationRunStatusResponse,
  RunResponse,
  SendMessageResponse,
} from "@deeix/api-contract";
import type { UserStorageQuotaDTO } from "@/shared/api/file-types";

// 回退（rewind）后的续聊锚点消息公开ID；后端响应已返回该字段，契约包暂未收录，此处本地补充。
export type ConversationDTO = ConversationResponse & {
  activeTipMessagePublicID?: string;
  // 会话级系统提示词快照；空串表示跟随全局默认。契约包暂未收录，此处本地补充。
  systemPrompt?: string;
};

// 会话级系统提示词更新请求；空串表示回退到全局默认。
export type UpdateConversationSystemPromptRequest = {
  systemPrompt: string;
};

export type MessageDeleteDTO = MessageDeleteResponse;

export type ConversationSearchResultDTO = ConversationSearchResultResponse;

export type ActiveConversationRunSnapshot = {
  runID: string;
  conversationPublicID: string;
};

export type ActiveConversationRunEvent =
  | { type: "snapshot"; runs: ActiveConversationRunSnapshot[] }
  | { type: "started" | "finished"; runID: string; conversationPublicID?: string };

export type ConversationSearchPageDTO = Omit<ConversationSearchPageResponse, "results"> & {
  results: ConversationSearchResultDTO[];
};

export type ConversationPreviewMessageDTO = ConversationPreviewMessageResponse;

export type ConversationDefaultModelCandidateDTO = ConversationDefaultModelCandidateResponse;

export type ConversationStatusFilter = "active" | "archived" | "all";
export type ConversationStarredFilter = "all" | "starred" | "unstarred";
export type ConversationShareFilter = "all" | "shared" | "unshared";
export type ConversationProjectFilter = "all" | "unassigned" | string;
export type ConversationProjectStatusFilter = "active" | "archived" | "all";
export type ConversationProjectMCPDefaultMode = "inherit" | "custom";

export type ConversationProjectDTO = Omit<ConversationProjectResponse, "mcpDefaultMode"> & {
  mcpDefaultMode: ConversationProjectMCPDefaultMode;
};

export type MessageDTO = Omit<
  MessageResponse,
  | "billingCost"
  | "modelIcon"
  | "modelVendor"
  | "platformModelName"
  | "processTrace"
  | "upstreamModelName"
> & {
  branchReason: "default" | "retry" | "edit";
  platformModelName?: string;
  upstreamModelName?: string;
  modelVendor?: string;
  modelIcon?: string;
  processTrace?: MessageProcessTraceDTO;
  myFeedback: "up" | "down" | "";
  billingCost?: MessageBillingCostDTO;
};

export type ConversationRunDTO = Omit<RunResponse, "taskType">;

export type ConversationRunStatusDTO = ConversationRunStatusResponse;

export type ConversationExportDTO = Omit<
  ConversationExportResponse,
  "compatibility" | "conversation" | "messages" | "runs"
> & {
  conversation: ConversationDTO;
  messages: MessageDTO[];
  runs: ConversationRunDTO[];
  compatibility: ConversationExportResponse["compatibility"];
};

export type MessageBillingCostDTO = MessageBillingCostResponse;

export type TraceBlockDTO = MessageTraceBlockResponse;

export type PromptTraceBlockDTO = Omit<MessagePromptTraceBlockResponse, "sourceRefs"> & {
  sourceRefs?: PromptTraceSourceDTO[];
};

export type PromptTraceSourceDTO = MessagePromptTraceSourceResponse;

export type ContextArtifactDTO = ContextArtifactResponse;

export type ConversationToolCallDetailDTO = ConversationToolCallDetailResponse;

export type PromptTraceDTO = Omit<MessagePromptTraceResponse, "blocks"> & {
  blocks: PromptTraceBlockDTO[];
};

export type ReasoningDeltaDTO = {
  event_type: string;
  item_id?: string;
  status?: string;
  kind: "summary_text" | "content_text" | "signature";
  signature?: string;
  encrypted_content?: string;
};

export type MessageProcessTraceDTO = Omit<
  MessageProcessTraceResponse,
  "events" | "process" | "promptTrace" | "tools" | "upstreamThink"
> & {
  process?: TraceBlockDTO;
  tools?: TraceBlockDTO;
  upstreamThink?: TraceBlockDTO;
  promptTrace?: PromptTraceDTO;
  events?: TraceEventDTO[];
  detailOmitted?: boolean;
};

export type TraceEventDTO = MessageTraceEventResponse;

// 会话创建可同时带上会话级系统提示词，避免创建后再补一次更新请求。
export type CreateConversationRequest = ContractCreateConversationRequest & {
  systemPrompt?: string;
};

export type CreateConversationProjectRequest = Omit<ContractCreateConversationProjectRequest, "mcpDefaultMode"> & {
  mcpDefaultMode?: ConversationProjectMCPDefaultMode;
};

export type UpdateConversationProjectRequest = Omit<ContractUpdateConversationProjectRequest, "mcpDefaultMode"> & {
  mcpDefaultMode?: ConversationProjectMCPDefaultMode;
};

export type ReorderConversationProjectsRequest = ContractReorderConversationProjectsRequest;

export type SetConversationProjectRequest = ContractSetConversationProjectRequest;

export type BatchSetConversationProjectRequest = ContractBatchSetConversationProjectRequest;

export type BatchSetConversationProjectResult = BatchSetConversationProjectResponse;

export type ConversationOptions = Record<string, unknown>;

export type UpstreamDebugInfo = ModelProbeDebugResponse;

export type RenameConversationRequest = ContractRenameConversationRequest;

export type UpdateConversationLabelsRequest = ContractUpdateConversationLabelsRequest;

export type SetConversationStarRequest = ContractSetConversationStarRequest;

export type SetConversationArchiveRequest = ContractSetConversationArchiveRequest;

export type DeleteConversationData = Omit<ConversationDeleteResponse, "quota"> & {
  quota?: UserStorageQuotaDTO;
};

export type CreateConversationShareRequest = ContractCreateConversationShareRequest;

export type ConversationShareDTO = ConversationShareResponse;

export type RevokeConversationSharesRequest = ContractRevokeConversationSharesRequest;

export type RevokeConversationSharesResult = RevokeConversationSharesResponse;

export type PublicSharedMessageDTO = Omit<PublicSharedMessageResponse, "processTrace"> & {
  processTrace?: MessageProcessTraceDTO;
};

export type PublicSharedConversationDTO = Omit<PublicSharedConversationResponse, "messages"> & {
  messages: PublicSharedMessageDTO[];
};

// 公开分享项目文件条目。后端公开 DTO 使用 camelCase json tag。
export type PublicSharedProjectFileDTO = {
  publicID: string;
  relativePath: string;
  fileName: string;
  entryType: string;
  mimeType: string;
  sizeBytes: number;
};

export type PublicSharedProjectFilesDTO = {
  files: PublicSharedProjectFileDTO[];
};

export type SetMessageFeedbackRequest = ContractSetMessageFeedbackRequest;

export type UpdateMessageRequest = ContractUpdateMessageRequest;

export type MessageFeedbackResult = Omit<MessageFeedbackResponse, "myFeedback"> & {
  myFeedback: "up" | "down" | "";
};

// Block state is a JSON object per block id: only the keys the user changed.
// The contract types it as `object`; the client narrows it with isUIBlockState.
type MessageUIStateValue = Record<string, unknown>;

// `null` clears a block; blocks left out of the map are not touched.
export type SetMessageUIStateRequest = {
  blocks: Record<string, MessageUIStateValue | null>;
};

export type MessageUIStateResult = Omit<MessageUIStateResponse, "uiState"> & {
  uiState: Record<string, MessageUIStateValue>;
};

export type MessageUIStateInput = Omit<ContractMessageUIStateInputRequest, "state"> & {
  state: MessageUIStateValue;
};

export type TemporaryChatUIStateInput = Omit<ContractTemporaryChatUIStateRequest, "state"> & {
  state: MessageUIStateValue;
};

export type AgentPermissionMode = "manual" | "auto" | "full";

export type AgentPermissions = {
  mode: AgentPermissionMode;
};

export type SendMessageRequest = Omit<ContractSendMessageRequest, "options" | "uiStates" | "agent_permissions"> & {
  agent_permissions?: AgentPermissions;
  options?: ConversationOptions;
  uiStates?: MessageUIStateInput[];
  // 本次请求是否使用流式上游调用；缺省 true，false 时后端改用非流式请求上游。
  stream?: boolean;
};

export type MediaImageRequest = {
  prompt: string;
  model?: string;
  options?: ConversationOptions;
  // 本次请求是否使用流式上游调用；缺省按协议能力，false 时改用非流式请求上游。
  stream?: boolean;
  clientRunID?: string;
  fileIDs?: string[];
  maskFileID?: string;
  parentMessagePublicID?: string;
  sourceMessagePublicID?: string;
  branchReason?: "default" | "retry" | "edit";
};

export type MediaVideoRequest = {
  prompt: string;
  model?: string;
  options?: ConversationOptions;
  clientRunID?: string;
  fileIDs?: string[];
  parentMessagePublicID?: string;
  sourceMessagePublicID?: string;
  branchReason?: "default" | "retry" | "edit";
};

export type MediaVideoExtensionRequest = Omit<ContractMediaVideoExtensionRequest, "options"> & {
  options?: ConversationOptions;
};

export type SendMessageResult = Omit<SendMessageResponse, "assistantMessage" | "metadataRefreshHint" | "userMessage"> & {
  userMessage: MessageDTO;
  assistantMessage: MessageDTO;
  metadataRefreshHint?: "pending" | "not_needed" | "skipped_no_titleable_content" | string;
};

export type TemporaryChatHistoryMessage = Omit<ContractTemporaryChatHistoryMessage, "content" | "role"> & {
  role: "user" | "assistant";
  content: string;
};

export type TemporaryChatMessageRequest = Omit<ContractTemporaryChatMessageRequest, "messages" | "options" | "uiStates"> & {
  options?: ConversationOptions;
  messages: TemporaryChatHistoryMessage[];
  uiStates?: TemporaryChatUIStateInput[];
  // 本次请求是否使用流式上游调用；缺省 true，false 时后端改用非流式请求上游。
  stream?: boolean;
};

export type StreamMessageEvent =
  | {
      type: "file_proc";
      seq?: number;
      message: string;
    }
  | {
      type: "rag_search";
      seq?: number;
      message: string;
    }
  | {
      type: "process_update";
      seq?: number;
      status: string;
      block?: TraceBlockDTO;
      trace?: MessageProcessTraceDTO;
    }
  | {
      type: "upstream_think_delta";
      seq?: number;
      status: string;
      title?: string;
      summary?: string;
      stage?: string;
      roundID?: string;
      eventID?: string;
      startedAt?: string;
      endedAt?: string;
      kind?: ReasoningDeltaDTO["kind"] | string;
      delta?: string;
      contentMarkdown?: string;
      block?: TraceBlockDTO;
      trace?: MessageProcessTraceDTO;
      reasoning?: ReasoningDeltaDTO;
    }
  | {
      type: "delta";
      seq?: number;
      delta: string;
      replace?: boolean;
    }
  | {
      type: "usage";
      seq?: number;
      input_tokens: number;
      output_tokens: number;
      cache_read_tokens: number;
      cache_write_tokens: number;
      reasoning_tokens: number;
    }
  | {
      type: "media_status";
      seq?: number;
      status: string;
      message: string;
      content_type?: string;
      // 异步视频任务的百分比进度（0-100）；仅 status="progress" 时携带。
      progress?: number;
    }
  | {
      type: "media_image_delta";
      seq?: number;
      index?: number;
      // 完整图片通常以 base64 内联下发；上游只返回地址时用 url 预览，二选一。
      b64_json?: string;
      url?: string;
      mime_type?: string;
      revised_prompt?: string;
    }
  | {
      type: "completed";
      seq?: number;
      data: SendMessageResult;
    }
  | {
      type: "moderation_checking";
      seq?: number;
    }
  | {
      type: "moderation_blocked";
      seq?: number;
      eventID?: string;
      direction?: "input" | "output" | string;
      categories?: string[];
      /** Non-empty means upstream usage incurred before a block is still billed; values match the ledger snapshot `billed_reason`. */
      billedReason?: string;
    }
  | {
      type: "compact_done";
      seq?: number;
      method: string;
      freed_tokens: number;
      kept_turns: number;
      summary_preview: string;
    }
  | {
      type: "error";
      seq?: number;
      status?: number;
      message: string;
      errorCode?: string;
      requestId?: string;
      debug?: UpstreamDebugInfo;
      data?: SendMessageResult;
    };

// 项目工作区文件节点。后端 Go 结构体无 json tag，按 PascalCase 序列化。
export type ProjectWorkspaceFileDTO = {
  PublicID: string;
  RelativePath: string;
  FileName: string;
  EntryType: string;
  Version: number;
  SizeBytes: number;
  MimeType: string;
};

export type ProjectWorkspaceDTO = {
  PublicID: string;
  StorageBytes: number;
  FileCount: number;
};

export type ProjectWorkspaceViewDTO = {
  Workspace: ProjectWorkspaceDTO;
  Files: ProjectWorkspaceFileDTO[];
};

// 回退预览条目。后端应用层类型无 json tag（PascalCase），读取时在 API 边界归一化为 camelCase。
export type ConversationRewindPreviewItemDTO = {
  relativePath: string;
  action: string;
  currentVersion?: number;
  targetVersion?: number;
  targetSizeBytes?: number;
};

export type ConversationRewindPreviewDTO = {
  messagePublicID: string;
  hasProjectFiles: boolean;
  items: ConversationRewindPreviewItemDTO[];
};

export type ConversationRewindResultDTO = {
  items: ConversationRewindPreviewItemDTO[];
  activeTipMessagePublicID: string;
};
