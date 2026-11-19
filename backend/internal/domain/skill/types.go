package skill

import (
	"time"
	"unicode"
	"unicode/utf8"
)

// IsTextContent 判断资源是否为可安全按文本读取的 UTF-8。
func IsTextContent(content []byte) bool {
	if !utf8.Valid(content) {
		return false
	}
	for len(content) > 0 {
		r, n := utf8.DecodeRune(content)
		if unicode.IsControl(r) && r != '\t' && r != '\r' && r != '\n' {
			return false
		}
		content = content[n:]
	}
	return true
}

const (
	// ScopeBuiltin 表示管理员维护的全局内置技能。
	ScopeBuiltin = "builtin"
	// ScopeUser 表示用户维护的个人自定义技能。
	ScopeUser = "user"
	// MaxUserResourceBytes 限制用户已安装技能的资源总量。
	MaxUserResourceBytes = 32 << 20
)

// File 描述以技能目录为根的资源文件。
type File struct {
	Path      string
	SizeBytes int64
	IsText    bool
	Content   []byte
}

// ImportSource 保存可重复预览的原始归档与候选目录。
type ImportSource struct {
	TokenHash   string
	OwnerUserID uint
	ExpiresAt   time.Time
	Archive     []byte
	Paths       []string
	GitHubSHA   string
	// GitHubRepo 与 GitHubSHA 一起定位 GitHub 来源；预览时只下载选中目录。
	GitHubRepo string
	Source     string
}

// ImportSnapshot 保存当前确认令牌所绑定的预览数据。
type ImportSnapshot struct {
	Skill Skill
	Files []File
}

// Skill 表示可在会话中按需加载的 SKILL.md 能力包。
type Skill struct {
	ID              uint
	Scope           string
	OwnerUserID     uint
	Title           string
	Trigger         string
	Description     string
	Markdown        string
	Enabled         bool
	SortOrder       int
	CreatedByUserID uint
	UpdatedByUserID uint
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
