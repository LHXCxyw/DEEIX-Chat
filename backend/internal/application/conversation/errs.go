package conversation

import (
	"errors"
	"strings"

	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/apperr"
)

// 错误码与对外文案是前端本地化依赖的 API 契约（apps/web/i18n/messages/*/errors.json 按错误码取文案），
// 因此用 apperr 随哨兵一起声明，传输层用 response.ErrorFrom / response.Describe 直接读取。
// apperr.NewMasked 的第三个参数保留原有内部文本，供日志与错误链使用。
// 仓储层哨兵暂时保留原始身份；transport 必须在边界显式映射为稳定的 apperr 契约。
var (
	ErrAgentPermissionUnsupported = apperr.New("agent.permission_unsupported", "unsupported agent permission: only edit_files is supported")
	ErrAgentEditRequired          = apperr.New("agent.edit_authorization_required", "explicit agent_permissions.edit_files authorization is required")
	ErrAgentDeleteDenied          = apperr.New("agent.delete_denied", "high-risk agent deletion is denied; use explicit manual file deletion")
	// ErrConversationNotFound 会话不存在或无权限。
	ErrConversationNotFound = apperr.New("conversation.not_found", "conversation not found")
	// ErrConversationEventNotFound 对话事件日志不存在。
	ErrConversationEventNotFound = apperr.New("conversation_event.not_found", "conversation event not found")
	// ErrToolCallNotFound 工具调用不存在或当前用户无权访问。
	ErrToolCallNotFound = apperr.New("tool_call.not_found", "tool call not found")
	// ErrConversationShareNotFound 会话分享不存在、已关闭或原会话已删除。
	ErrConversationShareNotFound = apperr.New("conversation_share.not_found", "conversation share not found")
	// ErrInvalidConversationShare 会话分享请求不合法。
	ErrInvalidConversationShare = apperr.New("conversation_share.invalid", "invalid conversation share")
	// ErrConversationShareSchemaOutdated 会话分享表结构未更新。
	ErrConversationShareSchemaOutdated = apperr.NewMasked("conversation_share.schema_outdated", "conversation share schema is outdated", "conversation share schema outdated")
	// ErrInvalidConversationTitle 会话标题不合法。
	ErrInvalidConversationTitle = apperr.New("conversation.invalid_title", "invalid conversation title")
	// ErrInvalidConversationSystemPrompt 会话系统提示词不合法。
	ErrInvalidConversationSystemPrompt = apperr.New("conversation.invalid_system_prompt", "invalid conversation system prompt")
	// ErrInvalidConversationLabels 会话标签不合法。
	ErrInvalidConversationLabels = apperr.New("request.invalid_conversation_labels", "invalid conversation labels")
	// ErrConversationProjectNotFound 会话项目不存在或无权限。
	ErrConversationProjectNotFound = apperr.New("conversation_project.not_found", "conversation project not found")
	// ErrInvalidConversationProject 会话项目请求不合法。
	ErrInvalidConversationProject = apperr.New("request.invalid_conversation_project", "invalid conversation project")
	// ErrConversationProjectLimitExceeded 单用户会话项目数量超限。
	ErrConversationProjectLimitExceeded = repository.ErrConversationProjectLimitExceeded
	// ErrInvalidFileReference 文件引用无效。
	ErrInvalidFileReference = apperr.New("file.invalid_reference", "invalid file reference")
	// ErrInvalidFileName 文件名不合法。
	ErrInvalidFileName = apperr.New("file.invalid_name", "invalid file name")
	// ErrFileNotFound 文件不存在。
	ErrFileNotFound = apperr.New("file.not_found", "file not found")
	// ErrProjectFileVersionConflict 文件已被修改或删除，需要重新读取后再保存。
	ErrProjectFileVersionConflict = apperr.New("project.file_version_conflict", "project file version conflict; reload before saving")
	// ErrArtifactNotFound 产物不存在、未提交或不属于当前用户。
	ErrArtifactNotFound = apperr.New("artifact.not_found", "artifact not found")
	// ErrArtifactSourceChanged 产物绑定的输入快照与当前工作区不一致。
	ErrArtifactSourceChanged = apperr.New("artifact.source_changed", "workspace changed since artifact was created; regenerate the artifact before publishing")
	// ErrArtifactPublishConflict 目标文件在发布前被修改或创建，发布未执行。
	ErrArtifactPublishConflict = apperr.New("artifact.publish_conflict", "target file changed before publish; reload and retry")
	// ErrInvalidProjectFileVersion 预期版本必须为非负整数。
	ErrInvalidProjectFileVersion = apperr.New("project.invalid_expected_version", "expected_version must be a non-negative integer")
	// ErrFileInUse 文件正在被头像、知识库等资源使用。
	ErrFileInUse = apperr.NewMasked("file.in_use", "file is in use", "file in use")
	// ErrFileLocked 文件已被锁定，禁止删除。
	ErrFileLocked = apperr.NewMasked("file.locked", "file is locked; unlock it before deleting", "file locked")
	// ErrStorageQuotaExceeded 用户存储配额超限（文件库总容量），与模型/渠道额度无关。
	// 仓储层仍返回 repository.ErrStorageQuotaExceeded，由应用边界转换为此带契约的哨兵。
	ErrStorageQuotaExceeded = apperr.NewMasked(MessageErrorCodeQuotaExceeded, "storage quota exceeded", "user storage quota exceeded")
	// ErrMediaArtifactStorageQuotaExceeded 媒体产物已生成，但保存进文件库时存储空间不足。
	// 与 ErrStorageQuotaExceeded 区分，避免用户误判为模型或渠道额度用尽。
	ErrMediaArtifactStorageQuotaExceeded = apperr.NewMasked(
		"media.storage_quota_exceeded",
		"generated media could not be saved: storage quota exceeded",
		"media artifact save rejected by user storage quota",
	)
	// ErrFileTooLarge 文件过大。
	ErrFileTooLarge = apperr.New("file.too_large", "file too large")
	// ErrMIMEBlocked 文件类型不被允许。
	ErrMIMEBlocked = apperr.NewMasked("file.type_blocked", "file type is not allowed", "mime blocked")
	// ErrDangerousMIMEType 危险文件类型不被允许。
	ErrDangerousMIMEType = apperr.NewMasked("file.type_blocked", "file type is not allowed", "dangerous file type not allowed")
	// ErrFileProcessingNotReady 文件处理尚未就绪。
	ErrFileProcessingNotReady = apperr.NewMasked("file.not_ready", "file processing is not ready", "file processing not ready")
	// ErrFileTooLargeForFullContext 文件过大，无法全文注入。
	ErrFileTooLargeForFullContext = apperr.NewMasked("file.too_large_for_context", "file is too large for full context", "file too large for full context")
	// ErrEmbeddingUnavailable 当前未配置可用 embedding，无法处理大文档 / RAG。
	ErrEmbeddingUnavailable = apperr.NewMasked("file.embedding_unavailable", "embedding is unavailable for current file capability", "embedding unavailable")
	// ErrInvalidKnowledgeBaseReference 知识库不存在、已停用或当前用户不可见。
	ErrInvalidKnowledgeBaseReference = apperr.New(MessageErrorCodeKnowledgeBaseInvalidReference, "invalid knowledge base reference")
	// ErrKnowledgeBaseUnavailable 当前未启用可用的知识库检索能力。
	ErrKnowledgeBaseUnavailable = apperr.NewMasked(MessageErrorCodeKnowledgeBaseUnavailable, "knowledge base retrieval is unavailable", "knowledge base retrieval unavailable")
	// ErrKnowledgeBaseNotReady 所选知识库尚无可检索文件。
	ErrKnowledgeBaseNotReady = apperr.NewMasked(MessageErrorCodeKnowledgeBaseNotReady, "selected knowledge base has no ready files", "knowledge base not ready")
	// ErrTooManyMessageFiles 单条消息文件数超限。
	ErrTooManyMessageFiles = apperr.NewMasked("message.too_many_files", "too many files in one message", "too many message files")
	// ErrTooManySelectedTools 单条消息选择的 MCP 工具数超限。
	ErrTooManySelectedTools = apperr.New("message.too_many_selected_tools", "too many selected tools")
	// ErrMultipleImageAttachmentProcessors 单条消息不能同时选择多个图片附件处理器。
	ErrMultipleImageAttachmentProcessors = apperr.NewMasked("message.multiple_image_processors", "select only one image attachment processor", "multiple image attachment processors selected")
	// ErrImageAttachmentProcessingFailed 图片附件处理器调用失败。
	ErrImageAttachmentProcessingFailed = apperr.NewMasked("mcp.image_processing_failed", "image processing tool failed", "image attachment processing failed")
	// ErrTooManySelectedSkills 单条消息选择的 Skill 数超限。
	ErrTooManySelectedSkills = apperr.New("message.too_many_selected_skills", "too many selected skills")
	// ErrSkillNotFound 技能不存在或当前用户不可用。
	ErrSkillNotFound = apperr.New("skill.not_found", "skill not found")
	// ErrInvalidSkillUse 技能使用入参不合法。
	ErrInvalidSkillUse = apperr.New("request.invalid_skill_use", "invalid skill use")
	// ErrInvalidMessageBranch 消息分支参数无效。
	ErrInvalidMessageBranch = apperr.New("message.invalid_branch", "invalid message branch")
	// ErrInvalidMessageContent 消息内容不合法。
	ErrInvalidMessageContent = apperr.New("message.invalid_content", "invalid message content")
	// ErrMessageNotFound 消息不存在或无权限。
	ErrMessageNotFound = apperr.New("message.not_found", "message not found")
	// ErrContextArtifactNotFound 上下文证据不存在或无权限。
	ErrContextArtifactNotFound = apperr.New("context_artifact.not_found", "context artifact not found")
	// ErrInvalidMessageUIState 消息组件状态快照不合法。
	ErrInvalidMessageUIState = apperr.New("message.invalid_ui_state", "invalid message ui state")
	// ErrMessageUIStateTargetInvalid 组件状态的目标消息不合法（非助手消息或不属于当前会话）。
	ErrMessageUIStateTargetInvalid = apperr.NewMasked("message.ui_state_target_invalid", "message ui state target invalid", "invalid message ui state target")
	// ErrInvalidMessageFeedback 消息反馈值不合法。
	ErrInvalidMessageFeedback = apperr.New("message.invalid_feedback", "invalid message feedback")
	// ErrMessageFeedbackTargetInvalid 反馈目标消息不合法。
	ErrMessageFeedbackTargetInvalid = apperr.NewMasked("message.feedback_target_invalid", "message feedback target invalid", "invalid message feedback target")
	// ErrMessageEditTargetInvalid 编辑目标消息不合法。
	ErrMessageEditTargetInvalid = apperr.NewMasked("message.edit_target_invalid", "message edit target invalid", "invalid message edit target")
	// ErrMessageEditStateInvalid 当前消息状态不允许编辑。
	ErrMessageEditStateInvalid = apperr.NewMasked("message.edit_state_invalid", "message edit state invalid", "invalid message edit state")
	// ErrMessageForkStateInvalid 当前消息状态不允许 fork。
	ErrMessageForkStateInvalid = apperr.New("conversation.message_fork_state_invalid", "message is still generating")
	// ErrMessageForkTargetInvalid 当前消息角色不允许 fork。
	ErrMessageForkTargetInvalid = apperr.New("conversation.message_fork_target_invalid", "only assistant messages can be forked")
	// ErrMessageForkHistoryIncomplete 消息祖先链超过安全上限或已损坏，无法完整 fork。
	ErrMessageForkHistoryIncomplete = apperr.New("conversation.message_fork_history_incomplete", "message history is too deep or incomplete")
	// ErrMessageDeleteTargetInvalid 当前消息角色不允许删除。
	ErrMessageDeleteTargetInvalid = apperr.New("conversation.message_delete_target_invalid", "only user or assistant messages can be deleted")
	// ErrMessageDeleteStateInvalid 当前消息状态不允许删除。
	ErrMessageDeleteStateInvalid = apperr.New("conversation.message_delete_state_invalid", "message is still generating")
	// ErrMessageDeleteRootInvalid 会话第一条消息不允许删除，否则历史将以助手消息开头。
	ErrMessageDeleteRootInvalid = apperr.New("conversation.message_delete_root_invalid", "cannot delete the first message")
	// ErrMessageRewindStateInvalid 当前存在进行中的生成，消息回退语义未定义，拒绝回退。
	ErrMessageRewindStateInvalid = apperr.New("conversation.message_rewind_state_invalid", "conversation has an in-progress generation")
	// ErrMessageRewindHistoryIncomplete 消息祖先链超过安全上限或已损坏，无法完整回退。
	ErrMessageRewindHistoryIncomplete = apperr.New("conversation.message_rewind_history_incomplete", "message history is too deep or incomplete")
	// ErrMessageParentDeleted 父消息已被删除，无法再挂在其下创建新消息。
	ErrMessageParentDeleted    = apperr.New("conversation.message_parent_deleted", "parent message was deleted")
	ErrModelRouteNotConfigured = apperr.NewMasked("llm.model_route_not_configured", "model route is not configured", "model route not configured")
	// ErrModelAccessDenied 当前用户无权使用此模型。
	ErrModelAccessDenied = apperr.NewMasked("llm.model_access_denied", "you do not have access to this model", "model access denied by group policy")
	// ErrUpstreamRequestFailed 上游请求失败。对外错误码与文案取决于上游错误特征，由 transport 按 MessageErrorCode /
	// messageErrorSummary 逐次判定，因此不在这里声明。
	ErrUpstreamRequestFailed = errors.New("upstream request failed")
	// ErrGeneratedMediaArtifactUnavailable 上游已完成媒体生成，但结果制品暂时无法获取或校验。
	ErrGeneratedMediaArtifactUnavailable = apperr.New(MessageErrorCodeMediaArtifactUnavailable, "generated media artifact is temporarily unavailable")
	// ErrMediaArtifactPending 上游已完成媒体生成，全部产物保存待重试，转交输出节点回收。
	ErrMediaArtifactPending = apperr.New("media.artifact_pending", "generated media artifact is pending retry")
	// ErrUpstreamEmptyResponse 上游返回空响应。
	ErrUpstreamEmptyResponse = apperr.NewMasked(MessageErrorCodeUpstreamEmptyResponse, "model returned empty response", "upstream returned empty response")
	// ErrUpstreamReasoningOnly 上游只返回了思考内容、没有正文（常见于推理模型的输出预算被思考耗尽）。
	ErrUpstreamReasoningOnly = apperr.NewMasked(MessageErrorCodeUpstreamReasoningOnly, "model returned reasoning without answer", "upstream returned reasoning only")
	// ErrToolRunFinalAnswerMissing 工具循环结束后上游仍未产出最终回答。
	ErrToolRunFinalAnswerMissing = apperr.New(MessageErrorCodeToolRunFinalAnswerMissing, "tool run ended without a final answer")
	// ErrMessageGenerationCanceled 用户主动停止生成。
	ErrMessageGenerationCanceled = apperr.New("conversation_run.canceled", "message generation canceled")
	// ErrMessageGenerationInterrupted 活跃生成租约消失，当前生成流无法继续恢复。
	ErrMessageGenerationInterrupted = apperr.New("conversation_run.stream_interrupted", "generation stream was interrupted; retry this message")
	// ErrInvalidMediaGenerationTask 媒体生成任务类型或输入不合法。
	ErrInvalidMediaGenerationTask = apperr.New("media.invalid_task", "invalid media generation task")
	// ErrMediaImagePromptRequired 图片任务提示词不能为空。
	ErrMediaImagePromptRequired = apperr.New("media.image_prompt_required", "image prompt is required")
	// ErrMediaImageGenerationRejectsInputs 图片生成任务不能携带输入图。
	ErrMediaImageGenerationRejectsInputs = apperr.New("media.image_generation_rejects_inputs", "image generation does not accept input images")
	// ErrMediaImageEditInputRequired 图片编辑任务必须携带至少一张输入图。
	ErrMediaImageEditInputRequired = apperr.New("media.image_edit_input_required", "image edit requires at least one input image")
	// ErrMediaImageEditTooManyInputs 图片编辑输入图数量超限。
	ErrMediaImageEditTooManyInputs = apperr.New("media.image_edit_too_many_inputs", "too many image edit input images")
	// ErrMediaImageEditInputInvalid 图片编辑输入图不合法。
	ErrMediaImageEditInputInvalid = apperr.New("media.image_edit_input_invalid", "image edit input image is invalid")
	// ErrMediaVideoPromptRequired 视频任务提示词不能为空。
	ErrMediaVideoPromptRequired = apperr.New("media.video_prompt_required", "video prompt is required")
	// ErrMediaVideoInputInvalid 视频生成输入不合法。
	ErrMediaVideoInputInvalid = apperr.New("media.video_input_invalid", "video generation input is invalid")
	// ErrMediaVideoReferenceURLUnavailable 参考素材无法签发上游可访问的限时 URL。
	ErrMediaVideoReferenceURLUnavailable = apperr.New("media.video_reference_url_unavailable", "video reference material cannot be exposed as an accessible url")
	// ErrMediaRouteProtocolMismatch 图片任务命中的路由协议与任务类型不匹配。
	ErrMediaRouteProtocolMismatch = apperr.New("media.route_protocol_mismatch", "media route protocol does not match task")
	// ErrMediaRequeryUnavailable 该运行缺少回查上游结果所需的信息（上游任务编号或渠道）。
	ErrMediaRequeryUnavailable = apperr.New("media.requery_unavailable", "this media task has no upstream task to requery")
	// ErrMediaVideoPollTimeout 平台侧等待预算耗尽而上游视频任务仍未终态：上游没有失败，
	// 任务通常仍在执行，结果可以稍后通过任务重查回收。
	ErrMediaVideoPollTimeout = apperr.New("media.video_poll_timeout", "video task is still processing upstream; waiting limit exceeded")
	// ErrDuplicateMessageGenerationRun 表示客户端重复提交同一个生成 run。
	ErrDuplicateMessageGenerationRun = apperr.NewMasked("message_generation_run.already_exists", "message generation run already exists", "duplicate message generation run")
)

// MediaRunContextError 承载媒体任务被前置校验拦下时的定位上下文：哪个运行、什么任务类型、
// 哪个协议、上游任务编号与运行状态。对外错误码与文案仍由被包裹的哨兵决定，errors.Is 判定不变。
type MediaRunContextError struct {
	Err            error
	RunID          string
	TaskType       string
	Protocol       string
	UpstreamID     uint
	UpstreamTaskID string
	Status         string
}

func (e *MediaRunContextError) Error() string { return e.Err.Error() }

func (e *MediaRunContextError) Unwrap() error { return e.Err }

// withRunContext 给媒体任务的校验错误挂上定位上下文，供边界层写入错误详情。
func withRunContext(err error, run *model.Run) error {
	if err == nil || run == nil {
		return err
	}
	return &MediaRunContextError{
		Err:            err,
		RunID:          strings.TrimSpace(run.RunID),
		TaskType:       strings.TrimSpace(run.TaskType),
		Protocol:       strings.TrimSpace(run.ProviderProtocol),
		UpstreamID:     run.UpstreamID,
		UpstreamTaskID: strings.TrimSpace(run.UpstreamTaskID),
		Status:         strings.TrimSpace(run.Status),
	}
}

// refineMediaArtifactSaveError 把媒体产物保存阶段的存储配额超限细化为专用错误码，
// 便于前端区分“生成失败”和“已生成但存不下”。其余错误保持原样。
func refineMediaArtifactSaveError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrStorageQuotaExceeded) {
		return ErrMediaArtifactStorageQuotaExceeded
	}
	return err
}

// mapMessageWriteError 把仓储层在消息写入与删除路径上返回的哨兵转换为应用层契约哨兵。
// 仓储层只表达存储语义，对外错误码与文案必须由应用边界收敛（约定见本文件顶部），
// 否则并发删除父消息、生成中删除等分支会退化成无错误码的 500。
func mapMessageWriteError(err error) error {
	switch {
	case errors.Is(err, repository.ErrMessageParentDeleted):
		return ErrMessageParentDeleted
	case errors.Is(err, repository.ErrMessageDeleteStateInvalid):
		return ErrMessageDeleteStateInvalid
	case errors.Is(err, repository.ErrMessageDeleteRootInvalid):
		return ErrMessageDeleteRootInvalid
	default:
		return err
	}
}
