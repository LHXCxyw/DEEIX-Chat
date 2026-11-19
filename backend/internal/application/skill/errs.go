package skill

import "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/apperr"

var (
	// ErrSkillNotFound 表示技能不存在或当前用户无权访问。
	ErrSkillNotFound = apperr.New("skill.not_found", "skill not found")
	// ErrInvalidSkill 表示技能参数不合法。
	ErrInvalidSkill = apperr.New("request.invalid_skill", "invalid skill")
	// ErrSkillConflict 表示触发词在当前作用域内已存在。
	ErrSkillConflict      = apperr.New("skill_trigger.already_exists", "skill trigger already exists")
	ErrGitHubSource       = apperr.New("skill.github_source_unavailable", "GitHub repository, ref or path unavailable")
	ErrGitHubAmbiguous    = apperr.New("skill.github_ref_ambiguous", "specify a GitHub ref or commit and path")
	ErrGitHubRateLimited  = apperr.New("skill.github_rate_limited", "GitHub rate limit exceeded")
	ErrImportTooLarge     = apperr.New("skill.import_too_large", "skill archive or resources too large")
	ErrGitHubUnavailable  = apperr.New("skill.github_unavailable", "GitHub skill source unavailable")
	ErrImportNotFound     = apperr.New("skill.import_not_found", "skill import not found or expired")
	ErrSkillQuotaExceeded = apperr.New("skill.resource_quota_exceeded", "skill resource quota exceeded")
)
