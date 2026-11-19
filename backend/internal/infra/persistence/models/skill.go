package models

import "time"

// SkillFile 保存个人技能的资源原始字节。
type SkillFile struct {
	SkillID   uint   `gorm:"primaryKey;autoIncrement:false"`
	Path      string `gorm:"primaryKey;size:1024"`
	SizeBytes int64  `gorm:"not null"`
	IsText    bool   `gorm:"not null;default:false"`
	Content   []byte `gorm:"not null"`
}

func (SkillFile) TableName() string { return "skill_files" }

// SkillImportSnapshot 保存来源、当前候选预览或已安装结果。
type SkillImportSnapshot struct {
	ID               uint      `gorm:"primaryKey"`
	OwnerUserID      uint      `gorm:"not null;index"`
	TokenHash        string    `gorm:"size:64;not null;uniqueIndex"`
	PreviewHash      *string   `gorm:"size:64;uniqueIndex"`
	ExpiresAt        time.Time `gorm:"not null;index"`
	Archive          []byte
	Metadata         []byte
	Payload          []byte
	InstalledSkillID uint `gorm:"not null;default:0"`
}

// TableName 使用独立表，避免旧版暂存的账号主键与多暂存结构冲突。
func (SkillImportSnapshot) TableName() string { return "skill_import_stages" }

// Skill 记录平台内置和用户自定义的 SKILL.md 能力包。
type Skill struct {
	ControlPlaneModel
	Scope           string `gorm:"size:32;not null;default:'user';index:idx_skills_scope;uniqueIndex:idx_skills_scope_owner_trigger;comment:作用域(builtin/user)"`
	OwnerUserID     uint   `gorm:"not null;default:0;index:idx_skills_owner;uniqueIndex:idx_skills_scope_owner_trigger;comment:所属用户ID，内置技能为0"`
	Title           string `gorm:"size:64;not null;default:'';comment:技能标题"`
	Trigger         string `gorm:"size:64;not null;default:'';index:idx_skills_trigger;uniqueIndex:idx_skills_scope_owner_trigger;comment:slash触发词，不含斜杠"`
	Description     string `gorm:"size:256;not null;default:'';comment:技能说明"`
	Markdown        string `gorm:"type:text;not null;default:'';comment:SKILL.md内容"`
	Enabled         bool   `gorm:"not null;default:true;index:idx_skills_enabled;comment:是否启用"`
	SortOrder       int    `gorm:"not null;default:0;index:idx_skills_sort_order;comment:排序值"`
	CreatedByUserID uint   `gorm:"not null;default:0;index:idx_skills_created_by;comment:创建人ID"`
	UpdatedByUserID uint   `gorm:"not null;default:0;index:idx_skills_updated_by;comment:最后更新人ID"`
}

// TableName 指定表名。
func (Skill) TableName() string {
	return "skills"
}
