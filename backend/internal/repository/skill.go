package repository

import (
	"context"
	"errors"

	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
)

// SkillRepository 定义技能持久化能力。
type SkillRepository interface {
	ListSkills(ctx context.Context, filter SkillListFilter, offset int, limit int) ([]domainskill.Skill, int64, error)
	GetSkill(ctx context.Context, id uint) (*domainskill.Skill, error)
	CreateSkill(ctx context.Context, item *domainskill.Skill) (*domainskill.Skill, error)
	PatchSkill(ctx context.Context, id uint, patch SkillPatch) (*domainskill.Skill, error)
	DeleteSkill(ctx context.Context, id uint) error
}

// ErrSkillResourceQuota 表示用户的技能资源超过限额。
var ErrSkillResourceQuota = errors.New("skill resource quota exceeded")

// SkillImportRepository 定义个人技能导入与资源持久化能力。
type SkillImportRepository interface {
	SaveSkillImportSource(ctx context.Context, source domainskill.ImportSource) error
	GetSkillImportSource(ctx context.Context, owner uint, tokenHash string) (*domainskill.ImportSource, error)
	SaveSkillImportPreview(ctx context.Context, owner uint, sourceHash, previewHash string, snapshot domainskill.ImportSnapshot) error
	ConfirmSkillImport(ctx context.Context, owner uint, tokenHash string) (*domainskill.Skill, error)
	// ConfirmBuiltinSkillImport 将管理员暂存的导入快照落库为全局内置技能。
	ConfirmBuiltinSkillImport(ctx context.Context, owner uint, tokenHash string) (*domainskill.Skill, error)
	ListSkillFiles(ctx context.Context, owner, id uint) ([]domainskill.File, error)
	GetSkillFile(ctx context.Context, owner, id uint, path string) (*domainskill.File, error)
	// 内置技能资源对所有用户可见，读取时不绑定归属用户。
	ListBuiltinSkillFiles(ctx context.Context, id uint) ([]domainskill.File, error)
	GetBuiltinSkillFile(ctx context.Context, id uint, path string) (*domainskill.File, error)
}

// SkillListFilter 描述技能列表筛选条件。
type SkillListFilter struct {
	IDs            []uint
	Query          string
	SearchMarkdown bool
	Scope          string
	OwnerUserID    *uint
	Enabled        *bool
	VisibleUserID  *uint
}

// SkillPatch 描述可更新的技能字段。
type SkillPatch struct {
	Title              *string
	Trigger            *string
	Description        *string
	Markdown           *string
	Enabled            *bool
	SortOrder          *int
	UpdatedByUserIDSet bool
	UpdatedByUserID    uint
}
