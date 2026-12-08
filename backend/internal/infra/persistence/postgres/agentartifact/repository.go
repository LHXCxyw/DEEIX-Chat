package agentartifact

import (
	"context"

	domain "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentartifact"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/dberror"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"gorm.io/gorm"
)

// Repo 持久化产物版本；草稿只在 staging 状态可写。
type Repo struct {
	db *gorm.DB
}

var _ repository.AgentArtifactRepository = (*Repo)(nil)

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) CreateDraft(ctx context.Context, artifact domain.Artifact) (*domain.Artifact, error) {
	if err := artifact.ValidateDraft(); err != nil {
		return nil, err
	}
	record := models.AgentArtifact{
		PublicID:          artifact.PublicID,
		OwnerUserID:       artifact.OwnerUserID,
		WorkspaceID:       artifact.WorkspaceID,
		SourceRunID:       artifact.SourceRunID,
		OperationID:       artifact.OperationID,
		Kind:              string(artifact.Kind),
		InputManifestHash: artifact.InputManifestHash,
		ImageRef:          artifact.ImageRef,
		Status:            string(domain.Staging),
	}
	if err := r.db.WithContext(ctx).Create(&record).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	item := toDomain(record)
	return &item, nil
}

func (r *Repo) AddFile(ctx context.Context, ownerUserID uint, publicID string, file domain.File) error {
	if err := file.Validate(); err != nil {
		return err
	}
	record, err := r.ownedArtifact(ctx, ownerUserID, publicID)
	if err != nil {
		return err
	}
	if record.Status != string(domain.Staging) {
		return repository.ErrConflict
	}
	item := models.AgentArtifactFile{ArtifactID: record.ID, RelativePath: file.RelativePath, SizeBytes: file.SizeBytes, SHA256: file.SHA256, MimeType: file.MimeType, StorageKey: file.StorageKey}
	if err := r.db.WithContext(ctx).Create(&item).Error; err != nil {
		return dberror.Translate(err)
	}
	return nil
}

func (r *Repo) Commit(ctx context.Context, ownerUserID uint, publicID string) (*domain.Artifact, error) {
	var committed *domain.Artifact
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var record models.AgentArtifact
		if err := tx.Where("owner_user_id = ? AND public_id = ?", ownerUserID, publicID).First(&record).Error; err != nil {
			return dberror.Translate(err)
		}
		if record.Status != string(domain.Staging) {
			return repository.ErrConflict
		}
		var aggregate struct {
			FileCount  int
			TotalBytes int64
		}
		if err := tx.Model(&models.AgentArtifactFile{}).Where("artifact_id = ?", record.ID).
			Select("COUNT(*) AS file_count, COALESCE(SUM(size_bytes), 0) AS total_bytes").Scan(&aggregate).Error; err != nil {
			return dberror.Translate(err)
		}
		if aggregate.FileCount < 1 || aggregate.FileCount > domain.MaxFiles || aggregate.TotalBytes < 0 || aggregate.TotalBytes > domain.MaxTotalBytes {
			return domain.ErrInvalid
		}
		result := tx.Model(&models.AgentArtifact{}).
			Where("id = ? AND status = ?", record.ID, string(domain.Staging)).
			Updates(map[string]any{
				"status":      string(domain.Committed),
				"file_count":  aggregate.FileCount,
				"total_bytes": aggregate.TotalBytes,
			})
		if result.Error != nil {
			return dberror.Translate(result.Error)
		}
		if result.RowsAffected != 1 {
			return repository.ErrConflict
		}
		var updated models.AgentArtifact
		if err := tx.Where("id = ?", record.ID).First(&updated).Error; err != nil {
			return dberror.Translate(err)
		}
		item := toDomain(updated)
		committed = &item
		return nil
	})
	if err != nil {
		return nil, err
	}
	return committed, nil
}

func (r *Repo) Get(ctx context.Context, ownerUserID uint, publicID string) (*domain.Artifact, error) {
	record, err := r.ownedArtifact(ctx, ownerUserID, publicID)
	if err != nil {
		return nil, err
	}
	item := toDomain(*record)
	return &item, nil
}

func (r *Repo) ListFiles(ctx context.Context, ownerUserID uint, publicID string) ([]domain.File, error) {
	record, err := r.ownedArtifact(ctx, ownerUserID, publicID)
	if err != nil {
		return nil, err
	}
	var rows []models.AgentArtifactFile
	if err := r.db.WithContext(ctx).Where("artifact_id = ?", record.ID).Order("relative_path ASC").Find(&rows).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	files := make([]domain.File, 0, len(rows))
	for _, row := range rows {
		files = append(files, domain.File{RelativePath: row.RelativePath, SizeBytes: row.SizeBytes, SHA256: row.SHA256, MimeType: row.MimeType, StorageKey: row.StorageKey})
	}
	return files, nil
}

func (r *Repo) DeleteDraft(ctx context.Context, ownerUserID uint, publicID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var record models.AgentArtifact
		if err := tx.Where("owner_user_id = ? AND public_id = ?", ownerUserID, publicID).First(&record).Error; err != nil {
			return dberror.Translate(err)
		}
		if record.Status != string(domain.Staging) {
			return repository.ErrConflict
		}
		if err := tx.Where("artifact_id = ?", record.ID).Delete(&models.AgentArtifactFile{}).Error; err != nil {
			return dberror.Translate(err)
		}
		result := tx.Where("id = ? AND status = ?", record.ID, string(domain.Staging)).Delete(&models.AgentArtifact{})
		if result.Error != nil {
			return dberror.Translate(result.Error)
		}
		if result.RowsAffected != 1 {
			return repository.ErrConflict
		}
		return nil
	})
}

// ownedArtifact 只按 owner 查询，避免跨用户读取产物。
func (r *Repo) ownedArtifact(ctx context.Context, ownerUserID uint, publicID string) (*models.AgentArtifact, error) {
	if ownerUserID == 0 || publicID == "" {
		return nil, repository.ErrInvalidInput
	}
	var record models.AgentArtifact
	if err := r.db.WithContext(ctx).Where("owner_user_id = ? AND public_id = ?", ownerUserID, publicID).First(&record).Error; err != nil {
		return nil, dberror.Translate(err)
	}
	return &record, nil
}

func toDomain(record models.AgentArtifact) domain.Artifact {
	return domain.Artifact{
		PublicID:          record.PublicID,
		OwnerUserID:       record.OwnerUserID,
		WorkspaceID:       record.WorkspaceID,
		SourceRunID:       record.SourceRunID,
		OperationID:       record.OperationID,
		Kind:              domain.Kind(record.Kind),
		InputManifestHash: record.InputManifestHash,
		ImageRef:          record.ImageRef,
		Status:            domain.Status(record.Status),
		FileCount:         record.FileCount,
		TotalBytes:        record.TotalBytes,
		CreatedAt:         record.CreatedAt,
		UpdatedAt:         record.UpdatedAt,
	}
}
