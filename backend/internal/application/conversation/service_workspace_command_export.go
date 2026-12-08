package conversation

import (
	"context"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	appartifact "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/agentartifact"
	domainartifact "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentartifact"
	domainagentstep "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentstep"
	runtime "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/agentruntime"
)

// artifactService 是会话侧使用的产物能力；提交用于命令导出，读取用于浏览器验证。
type artifactService interface {
	CreateCommitted(ctx context.Context, input appartifact.CommitInput) (*domainartifact.Artifact, error)
	Get(ctx context.Context, ownerUserID uint, publicID string) (*domainartifact.Artifact, error)
	Files(ctx context.Context, ownerUserID uint, publicID string) ([]domainartifact.File, error)
	OpenFile(ctx context.Context, ownerUserID uint, publicID string, relativePath string) (io.ReadCloser, domainartifact.File, error)
}

// SetArtifactService 注入产物服务；未注入时不注册命令导出能力。
func (s *Service) SetArtifactService(service artifactService) {
	s.artifactSvc = service
}

// normalizeExportPlan 校验模型声明的导出路径：相对、规范化、无重叠。
func normalizeExportPlan(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	if len(paths) > runtime.MaxExportPaths {
		return nil, runtime.ErrInvalid
	}
	seen := make(map[string]bool, len(paths))
	plan := make([]string, 0, len(paths))
	for _, raw := range paths {
		if !safeExportRelativePath(raw) {
			return nil, runtime.ErrInvalid
		}
		if seen[raw] {
			return nil, runtime.ErrInvalid
		}
		seen[raw] = true
		plan = append(plan, raw)
	}
	sort.Strings(plan)
	// 目录与其子路径同时声明会产生重复文件，直接拒绝。
	for i := 1; i < len(plan); i++ {
		if strings.HasPrefix(plan[i], plan[i-1]+"/") {
			return nil, runtime.ErrInvalid
		}
	}
	return plan, nil
}

func safeExportRelativePath(name string) bool {
	if name == "" || len(name) > 1024 || path.IsAbs(name) || path.Clean(name) != name {
		return false
	}
	if strings.ContainsAny(name, "\\:\x00") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// verifyCommandExports 用 runner 清单核对宿主侧实际复制出的文件，防止导出未声明的内容。
func verifyCommandExports(manifest []commandExportFile, collected []runtime.ExportedFile) ([]appartifact.InputFile, error) {
	if len(manifest) == 0 || len(manifest) != len(collected) {
		return nil, fmt.Errorf("导出清单数量不一致")
	}
	expected := make(map[string]commandExportFile, len(manifest))
	for _, item := range manifest {
		if _, exists := expected[item.Path]; exists {
			return nil, fmt.Errorf("导出清单存在重复路径")
		}
		expected[item.Path] = item
	}
	files := make([]appartifact.InputFile, 0, len(collected))
	for _, file := range collected {
		item, ok := expected[file.Path]
		if !ok || item.SizeBytes != file.SizeBytes || item.SHA256 != file.SHA256 || int64(len(file.Content)) != file.SizeBytes {
			return nil, fmt.Errorf("导出文件与运行器清单不匹配")
		}
		files = append(files, appartifact.InputFile{RelativePath: file.Path, Content: file.Content})
	}
	return files, nil
}

// commitCommandExports 只把成功命令声明的导出提交为产物；任何校验失败都不会产生可见产物。
func (s *Service) commitCommandExports(ctx context.Context, input ExecuteToolInput, operationID string, snapshotHash string, workspaceID uint, plan []string, parsed commandRunnerResult, result runtime.Result, execErr error) map[string]any {
	if len(plan) == 0 {
		return map[string]any{"status": "none"}
	}
	if execErr != nil || parsed.ExitCode != 0 || parsed.Timeout || parsed.OutputLimit {
		return map[string]any{"status": "skipped", "reason": "命令未成功结束，未导出"}
	}
	if parsed.ExportError != "" {
		return map[string]any{"status": "failed", "reason": parsed.ExportError}
	}
	if s.artifactSvc == nil {
		return map[string]any{"status": "failed", "reason": "产物导出未启用"}
	}
	files, err := verifyCommandExports(parsed.Exports, result.Exports)
	if err != nil {
		return map[string]any{"status": "failed", "reason": "导出清单校验失败"}
	}
	artifact, err := s.artifactSvc.CreateCommitted(ctx, appartifact.CommitInput{
		OwnerUserID:       input.UserID,
		WorkspaceID:       workspaceID,
		SourceRunID:       input.RunID,
		OperationID:       operationID,
		Kind:              domainartifact.KindCommandExport,
		InputManifestHash: snapshotHash,
		ImageRef:          s.agentRuntime.image,
		Files:             files,
	})
	if err != nil {
		return map[string]any{"status": "failed", "reason": "产物提交失败"}
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.RelativePath)
	}
	s.recordAgentStep(ctx, input, domainagentstep.KindCommandExport, artifact.PublicID, snapshotHash, map[string]any{
		"file_count":  artifact.FileCount,
		"total_bytes": artifact.TotalBytes,
		"files":       paths,
	})
	return map[string]any{
		"status":             "committed",
		"artifact_public_id": artifact.PublicID,
		"file_count":         artifact.FileCount,
		"total_bytes":        artifact.TotalBytes,
		"files":              paths,
	}
}
