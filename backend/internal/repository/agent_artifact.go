package repository

import (
	"context"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentartifact"
)

// AgentArtifactRepository 持久化执行产物版本。
// 草稿只在 staging 状态可追加文件；提交后内容不可变。
type AgentArtifactRepository interface {
	CreateDraft(ctx context.Context, artifact agentartifact.Artifact) (*agentartifact.Artifact, error)
	AddFile(ctx context.Context, ownerUserID uint, publicID string, file agentartifact.File) error
	// Commit 在数据库内统计已写入文件并原子切换为 committed，调用方无需传入计数。
	Commit(ctx context.Context, ownerUserID uint, publicID string) (*agentartifact.Artifact, error)
	Get(ctx context.Context, ownerUserID uint, publicID string) (*agentartifact.Artifact, error)
	ListFiles(ctx context.Context, ownerUserID uint, publicID string) ([]agentartifact.File, error)
	// DeleteDraft 仅删除 staging 草稿及其文件行；已提交产物返回 ErrConflict。
	DeleteDraft(ctx context.Context, ownerUserID uint, publicID string) error
}
