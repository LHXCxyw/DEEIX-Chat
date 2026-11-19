package skill

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

const importTTL = 10 * time.Minute

type ImportTicket struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	GitHubSHA string    `json:"githubSha,omitempty"`
	Source    string    `json:"source,omitempty"`
}

type ImportDiscovery struct {
	ImportTicket
	Paths []string `json:"paths"`
}

type ImportPreview struct {
	ImportTicket
	Path     string
	Skill    domainskill.Skill
	Files    []domainskill.File
	Warnings []string
}

// SkillInstallResult 描述一次 GitHub 安装的结果。
// 仓库内存在多个技能时返回候选目录，由调用方选择后再安装。
type SkillInstallResult struct {
	Skill      *domainskill.Skill
	Candidates []string
	NeedsPath  bool
}

// InstallFromGitHub 从公开 GitHub 仓库直接安装单个技能到用户个人技能库。
// 安装位置固定为当前用户，不接受作用域参数；仓库含多个技能且未指定目录时
// 返回候选列表，不擅自挑选。
func (s *Service) InstallFromGitHub(ctx context.Context, owner uint, url, ref, skillPath string) (*SkillInstallResult, error) {
	if owner == 0 {
		return nil, ErrInvalidSkill
	}
	discovery, err := s.StageGitHub(ctx, owner, url, ref, skillPath)
	if err != nil {
		return nil, err
	}
	selected := strings.TrimSpace(skillPath)
	if selected == "" {
		switch len(discovery.Paths) {
		case 0:
			return nil, ErrInvalidSkill
		case 1:
			selected = discovery.Paths[0]
		default:
			return &SkillInstallResult{Candidates: discovery.Paths, NeedsPath: true}, nil
		}
	}
	preview, err := s.PreviewImport(ctx, owner, discovery.Token, selected)
	if err != nil {
		return nil, err
	}
	item, err := s.ConfirmImport(ctx, owner, preview.Token)
	if err != nil {
		return nil, err
	}
	return &SkillInstallResult{Skill: item}, nil
}

func (s *Service) StageZIP(ctx context.Context, owner uint, data []byte) (*ImportDiscovery, error) {
	if owner == 0 {
		return nil, ErrInvalidSkill
	}
	limits := uploadImportLimits
	files, err := indexImportZIP(data, false, limits)
	if err != nil {
		return nil, err
	}
	paths := importCandidates(files, ".", false)
	if len(paths) == 0 {
		return nil, ErrInvalidSkill
	}
	// 上传 ZIP 体积有限，暂存前整包校验。
	if _, _, err := readImportZIP(ctx, files, "", limits); err != nil {
		return nil, err
	}
	return s.saveImportSource(ctx, owner, data, "zip", githubTarget{paths: paths})
}

// StageGitHub 只解析仓库结构并记录候选目录，不再下载整仓归档。
// 大型仓库（含大量素材/文档）因此不会触发归档体积上限。
func (s *Service) StageGitHub(ctx context.Context, owner uint, url, ref, skillPath string) (*ImportDiscovery, error) {
	if owner == 0 {
		return nil, ErrInvalidSkill
	}
	target, err := resolveGitHubTarget(ctx, skillGitHubClient, url, ref, skillPath)
	if err != nil {
		return nil, err
	}
	return s.saveImportSource(ctx, owner, nil, "github", target)
}

func (s *Service) saveImportSource(ctx context.Context, owner uint, archive []byte, source string, target githubTarget) (*ImportDiscovery, error) {
	store, err := s.importStore()
	if err != nil {
		return nil, err
	}
	token, hash, err := newImportToken()
	if err != nil {
		return nil, err
	}
	expires := time.Now().UTC().Add(importTTL).Truncate(time.Millisecond)
	if err := store.SaveSkillImportSource(ctx, domainskill.ImportSource{
		TokenHash: hash, OwnerUserID: owner, ExpiresAt: expires, Archive: archive,
		Paths: target.paths, GitHubSHA: target.sha, GitHubRepo: target.repo, Source: source,
	}); err != nil {
		return nil, mapImportError(err)
	}
	return &ImportDiscovery{ImportTicket: ImportTicket{token, expires, target.sha, source}, Paths: target.paths}, nil
}

func (s *Service) PreviewImport(ctx context.Context, owner uint, token, selected string) (*ImportPreview, error) {
	return s.previewImport(ctx, owner, token, selected, domainskill.ScopeUser)
}

// PreviewBuiltinImport 预览管理员上传的技能包，确认后将落库为全局内置技能。
func (s *Service) PreviewBuiltinImport(ctx context.Context, actor uint, token, selected string) (*ImportPreview, error) {
	return s.previewImport(ctx, actor, token, selected, domainskill.ScopeBuiltin)
}

func (s *Service) previewImport(ctx context.Context, owner uint, token, selected, scope string) (*ImportPreview, error) {
	hash, err := parseImportToken(owner, token)
	if err != nil || (selected != "." && !safeArchivePath(selected)) {
		return nil, ErrInvalidSkill
	}
	store, err := s.importStore()
	if err != nil {
		return nil, err
	}
	source, err := store.GetSkillImportSource(ctx, owner, hash)
	if err != nil {
		return nil, mapImportError(err)
	}
	if !slices.Contains(source.Paths, selected) {
		return nil, ErrInvalidSkill
	}
	archive, stripWrapper, limits := source.Archive, source.GitHubSHA != "", importLimitsFor(source.GitHubSHA != "")
	if source.GitHubRepo != "" {
		// GitHub 来源只下载选中目录并合成 ZIP（仓库相对路径）。
		archive, err = downloadGitHubSkillDirectory(ctx, skillGitHubClient, source.GitHubRepo, source.GitHubSHA, selected)
		if err != nil {
			return nil, err
		}
		stripWrapper, limits = false, uploadImportLimits
	}
	input, files, err := parseImportZIP(ctx, archive, selected, stripWrapper, limits)
	if err != nil {
		return nil, err
	}
	input.Enabled = true
	skillOwner := owner
	if scope == domainskill.ScopeBuiltin {
		// 内置技能全局共享，不绑定归属用户
		skillOwner = 0
	}
	item, err := normalizeWriteInput(input, scope, skillOwner, owner)
	if err != nil {
		return nil, err
	}
	previewToken, previewHash, err := newImportToken()
	if err != nil {
		return nil, err
	}
	if err := store.SaveSkillImportPreview(ctx, owner, hash, previewHash, domainskill.ImportSnapshot{Skill: *item, Files: files}); err != nil {
		return nil, mapImportError(err)
	}
	metadata := make([]domainskill.File, 0, len(files))
	var warnings []string
	for _, file := range files {
		metadata = append(metadata, domainskill.File{Path: file.Path, SizeBytes: file.SizeBytes, IsText: file.IsText})
		if len(warnings) == 0 && (strings.HasPrefix(file.Path, "scripts/") || strings.HasPrefix(string(file.Content), "#!")) {
			warnings = append(warnings, "安装不会执行技能内的脚本。")
		}
	}
	return &ImportPreview{ImportTicket: ImportTicket{previewToken, source.ExpiresAt, source.GitHubSHA, source.Source}, Path: selected, Skill: *item, Files: metadata, Warnings: warnings}, nil
}

func (s *Service) ConfirmImport(ctx context.Context, owner uint, token string) (*domainskill.Skill, error) {
	hash, err := parseImportToken(owner, token)
	if err != nil {
		return nil, err
	}
	store, err := s.importStore()
	if err != nil {
		return nil, err
	}
	item, err := store.ConfirmSkillImport(ctx, owner, hash)
	return item, mapImportError(err)
}

// ConfirmBuiltinImport 将管理员预览过的技能包安装为全局内置技能。
func (s *Service) ConfirmBuiltinImport(ctx context.Context, actor uint, token string) (*domainskill.Skill, error) {
	hash, err := parseImportToken(actor, token)
	if err != nil {
		return nil, err
	}
	store, err := s.importStore()
	if err != nil {
		return nil, err
	}
	item, err := store.ConfirmBuiltinSkillImport(ctx, actor, hash)
	return item, mapImportError(err)
}

func mapImportError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrImportNotFound
	case errors.Is(err, repository.ErrSkillResourceQuota):
		return ErrSkillQuotaExceeded
	default:
		return mapRepositoryError(err)
	}
}

func (s *Service) ListFiles(ctx context.Context, owner, id uint) ([]domainskill.File, error) {
	if owner == 0 || id == 0 {
		return nil, ErrInvalidSkill
	}
	store, err := s.importStore()
	if err != nil {
		return nil, err
	}
	files, err := store.ListSkillFiles(ctx, owner, id)
	return files, mapRepositoryError(err)
}

// ListBuiltinFiles 读取内置技能的资源清单（全局可见）。
func (s *Service) ListBuiltinFiles(ctx context.Context, id uint) ([]domainskill.File, error) {
	if id == 0 {
		return nil, ErrInvalidSkill
	}
	store, err := s.importStore()
	if err != nil {
		return nil, err
	}
	files, err := store.ListBuiltinSkillFiles(ctx, id)
	return files, mapRepositoryError(err)
}

// GetBuiltinFile 读取内置技能的单个资源文件（全局可见）。
func (s *Service) GetBuiltinFile(ctx context.Context, id uint, path string) (*domainskill.File, error) {
	if id == 0 || !safeArchivePath(path) {
		return nil, ErrInvalidSkill
	}
	store, err := s.importStore()
	if err != nil {
		return nil, err
	}
	file, err := store.GetBuiltinSkillFile(ctx, id, path)
	return file, mapRepositoryError(err)
}

func (s *Service) GetFile(ctx context.Context, owner, id uint, path string) (*domainskill.File, error) {
	if owner == 0 || id == 0 || !safeArchivePath(path) {
		return nil, ErrInvalidSkill
	}
	store, err := s.importStore()
	if err != nil {
		return nil, err
	}
	file, err := store.GetSkillFile(ctx, owner, id, path)
	return file, mapRepositoryError(err)
}

func (s *Service) importStore() (repository.SkillImportRepository, error) {
	store, ok := s.repo.(repository.SkillImportRepository)
	if !ok {
		return nil, errors.New("技能导入仓储未配置")
	}
	return store, nil
}

func newImportToken() (string, string, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", "", err
	}
	return hex.EncodeToString(secret[:]), importTokenHash(secret[:]), nil
}

func parseImportToken(owner uint, token string) (string, error) {
	if owner == 0 || len(token) != 64 {
		return "", ErrInvalidSkill
	}
	secret, err := hex.DecodeString(token)
	if err != nil {
		return "", ErrInvalidSkill
	}
	return importTokenHash(secret), nil
}

func importTokenHash(secret []byte) string {
	hash := sha256.Sum256(secret)
	return hex.EncodeToString(hash[:])
}
