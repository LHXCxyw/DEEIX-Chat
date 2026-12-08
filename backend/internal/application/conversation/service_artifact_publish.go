package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	domainartifact "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentartifact"
	domainagentstep "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentstep"
	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/conversation"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/agentruntime"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
)

// maxArtifactPublishBytes 是单文件发布的大小上限，与产物单文件上限一致。
const maxArtifactPublishBytes = 8 << 20

// ListArtifactFiles 返回已提交产物的文件清单。
func (s *Service) ListArtifactFiles(ctx context.Context, userID uint, publicID string) ([]domainartifact.File, error) {
	if s.artifactSvc == nil {
		return nil, agentruntime.ErrUnavailable
	}
	files, err := s.artifactSvc.Files(ctx, userID, publicID)
	if err != nil {
		if errors.Is(err, domainartifact.ErrNotFound) {
			return nil, ErrArtifactNotFound
		}
		return nil, err
	}
	return files, nil
}

// OpenArtifactFile 打开已提交产物内的单个文件，供鉴权下载。
func (s *Service) OpenArtifactFile(ctx context.Context, userID uint, publicID string, relativePath string) (io.ReadCloser, domainartifact.File, error) {
	if s.artifactSvc == nil {
		return nil, domainartifact.File{}, agentruntime.ErrUnavailable
	}
	reader, file, err := s.artifactSvc.OpenFile(ctx, userID, publicID, relativePath)
	if err != nil {
		if errors.Is(err, domainartifact.ErrNotFound) {
			return nil, domainartifact.File{}, ErrArtifactNotFound
		}
		return nil, domainartifact.File{}, err
	}
	return reader, file, nil
}

// addArtifactPublishTool 注册“把产物单文件写回工作区”的工具；需要文件编辑权限。
func (s *Service) addArtifactPublishTool(r *selectedToolRuntime, p AgentPermissions) {
	if s.artifactSvc == nil || !p.EditFiles {
		return
	}
	definition := llm.ToolDefinition{
		Name:        "artifact_publish",
		Description: "把 workspace_run_command 导出的已提交产物中的单个文件写回当前工作区。源工作区在产物生成后发生变化、或目标文件已被修改时拒绝写入并保留产物；写入需要用户审批。仅支持一次一个文件，路径必须是工作区相对路径。",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"artifact_id":{"type":"string","minLength":1,"maxLength":64},"source_path":{"type":"string","minLength":1,"maxLength":1024},"target_path":{"type":"string","minLength":1,"maxLength":1024}},"required":["artifact_id","source_path","target_path"],"additionalProperties":false}`),
	}
	r.definitions = append(r.definitions, definition)
	r.nameMap[definition.Name] = definition.Name
	r.schemas[definition.Name] = definition.InputSchema
}

// executeArtifactPublish 按“源快照未变 + 目标版本匹配”条件发布单个文件。
func (s *Service) executeArtifactPublish(ctx context.Context, input ExecuteToolInput) (string, error) {
	if err := ValidateAgentPermissions(input.AgentPermissions); err != nil {
		return "", err
	}
	if !input.AgentPermissions.EditFiles {
		return "", agentruntime.ErrDenied
	}
	if s.artifactSvc == nil {
		return "", agentruntime.ErrUnavailable
	}
	var args struct {
		ArtifactID string `json:"artifact_id"`
		SourcePath string `json:"source_path"`
		TargetPath string `json:"target_path"`
	}
	dec := json.NewDecoder(strings.NewReader(input.ArgumentsJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&args); err != nil {
		return "", err
	}
	if strings.TrimSpace(args.ArtifactID) == "" || len(args.ArtifactID) > 64 {
		return "", agentruntime.ErrInvalid
	}
	sourcePath, err := domainartifact.NormalizePath(args.SourcePath)
	if err != nil {
		return "", agentruntime.ErrInvalid
	}
	targetPath, err := normalizeProjectFilePath(args.TargetPath)
	if err != nil {
		return "", err
	}
	artifact, err := s.artifactSvc.Get(ctx, input.UserID, args.ArtifactID)
	if err != nil || artifact.Status != domainartifact.Committed {
		return "", ErrArtifactNotFound
	}
	workspace, err := s.agentToolWorkspace(ctx, input, true)
	if err != nil {
		return "", err
	}
	if artifact.WorkspaceID != workspace.ID {
		return "", agentruntime.ErrDenied
	}
	// 源版本：产物绑定的输入快照必须与当前工作区一致，避免把旧产物写进已变化的项目。
	_, _, currentSnapshot, err := s.commandSnapshot(ctx, input)
	if err != nil {
		return "", err
	}
	if currentSnapshot != artifact.InputManifestHash {
		return "", ErrArtifactSourceChanged
	}
	reader, meta, err := s.artifactSvc.OpenFile(ctx, input.UserID, artifact.PublicID, sourcePath)
	if err != nil {
		return "", ErrArtifactNotFound
	}
	if meta.SizeBytes > maxArtifactPublishBytes {
		_ = reader.Close()
		return "", ErrFileTooLarge
	}
	data, readErr := io.ReadAll(io.LimitReader(reader, maxArtifactPublishBytes+1))
	closeErr := reader.Close()
	if err := errors.Join(readErr, closeErr); err != nil {
		return "", err
	}
	if int64(len(data)) > maxArtifactPublishBytes {
		return "", ErrFileTooLarge
	}
	if commandHash(data) != meta.SHA256 {
		return "", fmt.Errorf("产物内容校验失败")
	}
	// 目标版本：按当前文件版本条件写入，创建与覆盖分别校验。
	files, err := s.repo.ListProjectFiles(ctx, input.UserID, workspace.ID)
	if err != nil {
		return "", err
	}
	expected, expectedID := artifactPublishExpected(files, targetPath)
	written, err := s.writeAgentWorkspaceFile(ctx, input, targetPath, data, &expected, expectedID)
	if errors.Is(err, ErrProjectFileVersionConflict) {
		return "", ErrArtifactPublishConflict
	}
	if err != nil {
		return "", err
	}
	s.recordAgentStep(ctx, input, domainagentstep.KindArtifactPublish, artifact.PublicID, artifact.InputManifestHash, map[string]any{
		"source_path": sourcePath,
		"target_path": written.RelativePath,
		"version":     written.Version,
		"sha256":      written.SHA256,
	})
	return marshalProjectToolResult(map[string]any{
		"artifact_id": artifact.PublicID,
		"source_path": sourcePath,
		"target_path": written.RelativePath,
		"file_id":     written.PublicID,
		"version":     written.Version,
		"sha256":      written.SHA256,
		"size_bytes":  written.SizeBytes,
	})
}

// artifactPublishExpected 返回目标路径的当前版本与文件 ID；不存在时按“仅创建”处理。
func artifactPublishExpected(files []model.ProjectFile, target string) (int, string) {
	for _, file := range files {
		if file.RelativePath == target {
			return file.Version, file.PublicID
		}
	}
	return 0, ""
}
