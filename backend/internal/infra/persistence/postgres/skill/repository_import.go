package skill

import (
	"context"
	"encoding/json"
	"time"

	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/dberror"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

var _ repository.SkillImportRepository = (*Repo)(nil)

type importMetadata struct {
	Paths      []string
	GitHubSHA  string
	GitHubRepo string
	Source     string
}

// 使用账号行锁串行化同一账号的预览、确认及硬删除，避免并发超额或删除后产生孤儿记录。
func lockImportOwner(tx *gorm.DB, owner uint) error {
	var user models.User
	return tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, owner).Error
}

func (r *Repo) SaveSkillImportSource(ctx context.Context, source domainskill.ImportSource) error {
	metadata, err := json.Marshal(importMetadata{source.Paths, source.GitHubSHA, source.GitHubRepo, source.Source})
	if err != nil {
		return err
	}
	return dberror.Translate(r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockImportOwner(tx, source.OwnerUserID); err != nil {
			return err
		}
		owner, now := source.OwnerUserID, time.Now()
		if !source.ExpiresAt.After(now) {
			return repository.ErrNotFound
		}
		if err := tx.Where("owner_user_id = ? AND expires_at <= ?", owner, now).Delete(&models.SkillImportSnapshot{}).Error; err != nil {
			return err
		}
		var old []uint
		if err := tx.Model(&models.SkillImportSnapshot{}).Where("owner_user_id = ? AND installed_skill_id = 0", owner).Order("id DESC").Offset(1).Pluck("id", &old).Error; err != nil {
			return err
		}
		if len(old) != 0 {
			if err := tx.Delete(&models.SkillImportSnapshot{}, old).Error; err != nil {
				return err
			}
		}
		record := models.SkillImportSnapshot{OwnerUserID: owner, TokenHash: source.TokenHash, Archive: source.Archive, Metadata: metadata, ExpiresAt: source.ExpiresAt}
		return tx.Session(&gorm.Session{Logger: logger.Discard}).Create(&record).Error
	}))
}

func (r *Repo) GetSkillImportSource(ctx context.Context, owner uint, tokenHash string) (*domainskill.ImportSource, error) {
	var record models.SkillImportSnapshot
	err := r.db.WithContext(ctx).Select("archive", "metadata", "expires_at").Where("owner_user_id = ? AND token_hash = ? AND expires_at > ? AND installed_skill_id = 0", owner, tokenHash, time.Now()).Take(&record).Error
	if err != nil {
		return nil, dberror.Translate(err)
	}
	var metadata importMetadata
	if err := json.Unmarshal(record.Metadata, &metadata); err != nil {
		return nil, err
	}
	return &domainskill.ImportSource{OwnerUserID: owner, TokenHash: tokenHash, ExpiresAt: record.ExpiresAt, Archive: record.Archive, Paths: metadata.Paths, GitHubSHA: metadata.GitHubSHA, GitHubRepo: metadata.GitHubRepo, Source: metadata.Source}, nil
}

func (r *Repo) SaveSkillImportPreview(ctx context.Context, owner uint, sourceHash, previewHash string, snapshot domainskill.ImportSnapshot) error {
	payload, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	return dberror.Translate(r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockImportOwner(tx, owner); err != nil {
			return err
		}
		result := tx.Session(&gorm.Session{Logger: logger.Discard}).Model(&models.SkillImportSnapshot{}).
			Where("owner_user_id = ? AND token_hash = ? AND expires_at > ? AND installed_skill_id = 0", owner, sourceHash, time.Now()).
			Updates(map[string]any{"preview_hash": previewHash, "payload": payload})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return repository.ErrNotFound
		}
		return nil
	}))
}

func (r *Repo) CleanupExpiredSkillImports(ctx context.Context, now time.Time) error {
	return dberror.Translate(r.db.WithContext(ctx).Where("expires_at <= ?", now).Delete(&models.SkillImportSnapshot{}).Error)
}

func (r *Repo) ConfirmSkillImport(ctx context.Context, owner uint, tokenHash string) (*domainskill.Skill, error) {
	return r.confirmSkillImport(ctx, owner, tokenHash, domainskill.ScopeUser)
}

// ConfirmBuiltinSkillImport 把管理员确认的导入快照安装为全局内置技能。
func (r *Repo) ConfirmBuiltinSkillImport(ctx context.Context, owner uint, tokenHash string) (*domainskill.Skill, error) {
	return r.confirmSkillImport(ctx, owner, tokenHash, domainskill.ScopeBuiltin)
}

func (r *Repo) confirmSkillImport(ctx context.Context, owner uint, tokenHash, scope string) (*domainskill.Skill, error) {
	var created *domainskill.Skill
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockImportOwner(tx, owner); err != nil {
			return err
		}
		var snapshot models.SkillImportSnapshot
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("owner_user_id = ? AND preview_hash = ? AND expires_at > ?", owner, tokenHash, time.Now()).
			Take(&snapshot).Error; err != nil {
			return err
		}
		if snapshot.InstalledSkillID != 0 {
			var record models.Skill
			query := tx.Where("scope = ?", scope)
			if scope == domainskill.ScopeUser {
				query = query.Where("owner_user_id = ?", owner)
			}
			if err := query.First(&record, snapshot.InstalledSkillID).Error; err != nil {
				return err
			}
			item := toDomain(record)
			created = &item
			return nil
		}
		var payload domainskill.ImportSnapshot
		if err := json.Unmarshal(snapshot.Payload, &payload); err != nil {
			return err
		}
		var usage int64
		// 资源总量限额只约束个人技能；内置技能由管理员维护，不受单用户配额限制。
		if scope == domainskill.ScopeUser {
			if err := ownedFiles(tx, owner).Select("COALESCE(SUM(skill_files.size_bytes), 0)").Scan(&usage).Error; err != nil {
				return err
			}
		}
		files := make([]models.SkillFile, 0, len(payload.Files))
		for _, file := range payload.Files {
			content := file.Content
			if content == nil {
				content = []byte{}
			}
			if scope == domainskill.ScopeUser {
				usage += int64(len(content))
				if usage > domainskill.MaxUserResourceBytes {
					return repository.ErrSkillResourceQuota
				}
			}
			files = append(files, models.SkillFile{Path: file.Path, SizeBytes: int64(len(content)), IsText: domainskill.IsTextContent(content), Content: content})
		}
		payload.Skill.Scope = scope
		payload.Skill.OwnerUserID = 0
		if scope == domainskill.ScopeUser {
			payload.Skill.OwnerUserID = owner
		}
		privateTx := tx.Session(&gorm.Session{Logger: logger.Discard})
		item, err := NewRepo(privateTx).CreateSkill(ctx, &payload.Skill)
		if err != nil {
			return err
		}
		for i := range files {
			files[i].SkillID = item.ID
		}
		if len(files) > 0 {
			if err := privateTx.Create(&files).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&snapshot).Updates(map[string]any{"installed_skill_id": item.ID, "archive": nil, "metadata": nil, "payload": nil}).Error; err != nil {
			return err
		}
		created = item
		return nil
	})
	if err != nil {
		return nil, dberror.Translate(err)
	}
	return created, nil
}

func ownedFiles(db *gorm.DB, owner uint) *gorm.DB {
	return db.Model(&models.SkillFile{}).
		Joins("JOIN skills ON skills.id = skill_files.skill_id").
		Where("skills.scope = ? AND skills.owner_user_id = ?", domainskill.ScopeUser, owner)
}

func (r *Repo) ListSkillFiles(ctx context.Context, owner, id uint) ([]domainskill.File, error) {
	db := r.db.WithContext(ctx)
	var parent models.Skill
	if err := db.Select("id").Where("id = ? AND scope = ? AND owner_user_id = ?", id, domainskill.ScopeUser, owner).Take(&parent).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	files := make([]domainskill.File, 0)
	err := ownedFiles(db, owner).Select("skill_files.path, skill_files.size_bytes, skill_files.is_text").Where("skill_files.skill_id = ?", id).
		Order("skill_files.path ASC").Scan(&files).Error
	return files, dberror.Translate(err)
}

func (r *Repo) GetSkillFile(ctx context.Context, owner, id uint, path string) (*domainskill.File, error) {
	var file models.SkillFile
	err := ownedFiles(r.db.WithContext(ctx), owner).Select("skill_files.*").
		Where("skill_files.skill_id = ? AND skill_files.path = ?", id, path).Take(&file).Error
	if err != nil {
		return nil, dberror.Translate(err)
	}
	return &domainskill.File{Path: file.Path, SizeBytes: file.SizeBytes, IsText: file.IsText, Content: file.Content}, nil
}

func builtinFiles(db *gorm.DB) *gorm.DB {
	return db.Model(&models.SkillFile{}).
		Joins("JOIN skills ON skills.id = skill_files.skill_id").
		Where("skills.scope = ?", domainskill.ScopeBuiltin)
}

// ListBuiltinSkillFiles 读取内置技能的资源清单；内置技能全局可见，无需归属校验。
func (r *Repo) ListBuiltinSkillFiles(ctx context.Context, id uint) ([]domainskill.File, error) {
	db := r.db.WithContext(ctx)
	var parent models.Skill
	if err := db.Select("id").Where("id = ? AND scope = ?", id, domainskill.ScopeBuiltin).Take(&parent).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	files := make([]domainskill.File, 0)
	err := builtinFiles(db).Select("skill_files.path, skill_files.size_bytes, skill_files.is_text").
		Where("skill_files.skill_id = ?", id).Order("skill_files.path ASC").Scan(&files).Error
	return files, dberror.Translate(err)
}

// GetBuiltinSkillFile 读取内置技能的单个资源文件。
func (r *Repo) GetBuiltinSkillFile(ctx context.Context, id uint, path string) (*domainskill.File, error) {
	var file models.SkillFile
	err := builtinFiles(r.db.WithContext(ctx)).Select("skill_files.*").
		Where("skill_files.skill_id = ? AND skill_files.path = ?", id, path).Take(&file).Error
	if err != nil {
		return nil, dberror.Translate(err)
	}
	return &domainskill.File{Path: file.Path, SizeBytes: file.SizeBytes, IsText: file.IsText, Content: file.Content}, nil
}
