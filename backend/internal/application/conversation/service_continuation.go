package conversation

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	domainagentstep "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentstep"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/agentruntime"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"go.uber.org/zap"
)

const continuationContextToolName = "workspace_continuation_context"

// SetAgentStepRepository 注入步骤仓库；未注入时不注册续跑上下文工具，也不记录步骤。
func (s *Service) SetAgentStepRepository(repo repository.AgentStepRepository) {
	s.agentSteps = repo
}

// workspaceVersion 计算工作区文件版本哈希，供步骤记录与续跑比较使用。
func (s *Service) workspaceVersion(ctx context.Context, userID uint, workspaceID uint) (string, error) {
	files, err := s.repo.ListProjectFiles(ctx, userID, workspaceID)
	if err != nil {
		return "", err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].RelativePath < files[j].RelativePath })
	type version struct {
		ID      uint
		Path    string
		Version int
		Hash    string
	}
	versions := make([]version, 0, len(files))
	for _, file := range files {
		versions = append(versions, version{file.ID, file.RelativePath, file.Version, file.SHA256})
	}
	raw, err := json.Marshal([]any{workspaceID, versions})
	if err != nil {
		return "", err
	}
	return commandHash(raw), nil
}

// recordAgentStep 仅在工具成功确认结果后记录步骤；记录失败不影响工具结果。
func (s *Service) recordAgentStep(ctx context.Context, input ExecuteToolInput, kind domainagentstep.Kind, artifactID string, manifestHash string, summary map[string]any) {
	if s.agentSteps == nil || input.RunID == "" {
		return
	}
	workspaceVersion := ""
	if workspace, err := s.agentToolWorkspace(ctx, input, false); err == nil {
		workspaceVersion, _ = s.workspaceVersion(ctx, input.UserID, workspace.ID)
	}
	raw, err := json.Marshal(summary)
	if err != nil {
		raw = []byte("{}")
	}
	step := domainagentstep.Step{
		OwnerUserID:       input.UserID,
		ConversationID:    input.ConversationID,
		MessageID:         input.MessageID,
		RunID:             input.RunID,
		Kind:              kind,
		Status:            domainagentstep.StatusConfirmed,
		Summary:           string(raw),
		ArtifactPublicID:  artifactID,
		InputManifestHash: manifestHash,
		WorkspaceVersion:  workspaceVersion,
	}
	if err := s.agentSteps.Create(ctx, step); err != nil && s.logger != nil {
		s.logger.Warn("记录执行步骤失败", zap.Error(err))
	}
}

// addContinuationContextTool 注册只读的续跑上下文工具：返回最近一次运行的已确认步骤与工作区变化。
func (s *Service) addContinuationContextTool(r *selectedToolRuntime) {
	if s.agentSteps == nil {
		return
	}
	definition := llm.ToolDefinition{
		Name:        continuationContextToolName,
		Description: "读取本会话最近一次运行的已确认步骤（命令导出、浏览器验证、产物发布）与对应产物 ID，并比较当时的工作区版本。用于中断或服务重启后人工续跑：工作区已变化时先向用户确认版本并重验受影响步骤，结果不明且可能已写入的步骤不得自动重复。",
		InputSchema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
	}
	r.definitions = append(r.definitions, definition)
	r.nameMap[definition.Name] = definition.Name
	r.schemas[definition.Name] = definition.InputSchema
}

// executeContinuationContext 返回最近运行的步骤与工作区是否变化。
func (s *Service) executeContinuationContext(ctx context.Context, input ExecuteToolInput) (string, error) {
	if s.agentSteps == nil {
		return "", agentruntime.ErrUnavailable
	}
	if input.ConversationID == 0 {
		return "", agentruntime.ErrInvalid
	}
	runID, steps, err := s.agentSteps.LatestRunSteps(ctx, input.UserID, input.ConversationID)
	if err != nil {
		return "", err
	}
	recordedVersion := ""
	for index := len(steps) - 1; index >= 0; index-- {
		if steps[index].WorkspaceVersion != "" {
			recordedVersion = steps[index].WorkspaceVersion
			break
		}
	}
	currentVersion := ""
	if workspace, workspaceErr := s.agentToolWorkspace(ctx, input, false); workspaceErr == nil {
		currentVersion, _ = s.workspaceVersion(ctx, input.UserID, workspace.ID)
	}
	changed := recordedVersion != "" && currentVersion != "" && recordedVersion != currentVersion
	items := make([]map[string]any, 0, len(steps))
	for _, step := range steps {
		items = append(items, map[string]any{
			"sequence":            step.Sequence,
			"kind":                string(step.Kind),
			"status":              step.Status,
			"artifact_public_id":  step.ArtifactPublicID,
			"input_manifest_hash": step.InputManifestHash,
			"summary":             json.RawMessage(step.Summary),
			"created_at":          step.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return marshalProjectToolResult(map[string]any{
		"source_run_id":              runID,
		"steps":                      items,
		"workspace_changed":          changed,
		"recorded_workspace_version": recordedVersion,
		"current_workspace_version":  currentVersion,
		"note":                       "仅返回已确认步骤供人工续跑；不得自动重复结果不明的写入，工作区变化时需用户确认版本并重验受影响步骤。",
	})
}
