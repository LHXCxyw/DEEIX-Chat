package agentstep

import (
	"context"

	domain "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentstep"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/dberror"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"gorm.io/gorm"
)

// Repo 持久化运行步骤；序号在运行内由数据库事务分配。
type Repo struct {
	db *gorm.DB
}

var _ repository.AgentStepRepository = (*Repo)(nil)

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) Create(ctx context.Context, step domain.Step) error {
	if err := step.Validate(); err != nil {
		return err
	}
	status := step.Status
	if status == "" {
		status = domain.StatusConfirmed
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var maxSequence int
		if err := tx.Model(&models.AgentRunStep{}).Where("run_id = ?", step.RunID).
			Select("COALESCE(MAX(sequence), 0)").Scan(&maxSequence).Error; err != nil {
			return dberror.Translate(err)
		}
		record := models.AgentRunStep{
			OwnerUserID:       step.OwnerUserID,
			ConversationID:    step.ConversationID,
			MessageID:         step.MessageID,
			RunID:             step.RunID,
			Sequence:          maxSequence + 1,
			Kind:              string(step.Kind),
			Status:            status,
			Summary:           step.Summary,
			ArtifactPublicID:  step.ArtifactPublicID,
			InputManifestHash: step.InputManifestHash,
			WorkspaceVersion:  step.WorkspaceVersion,
		}
		return dberror.Translate(tx.Create(&record).Error)
	})
}

func (r *Repo) LatestRunSteps(ctx context.Context, ownerUserID uint, conversationID uint) (string, []domain.Step, error) {
	if ownerUserID == 0 || conversationID == 0 {
		return "", nil, repository.ErrInvalidInput
	}
	var latest models.AgentRunStep
	err := r.db.WithContext(ctx).Where("owner_user_id = ? AND conversation_id = ?", ownerUserID, conversationID).
		Order("id DESC").First(&latest).Error
	if err != nil {
		if dberror.IsRecordNotFound(err) {
			return "", nil, nil
		}
		return "", nil, dberror.Translate(err)
	}
	var rows []models.AgentRunStep
	if err := r.db.WithContext(ctx).Where("run_id = ?", latest.RunID).Order("sequence ASC").Find(&rows).Error; err != nil {
		return "", nil, dberror.Translate(err)
	}
	steps := make([]domain.Step, 0, len(rows))
	for _, row := range rows {
		steps = append(steps, domain.Step{
			OwnerUserID:       row.OwnerUserID,
			ConversationID:    row.ConversationID,
			MessageID:         row.MessageID,
			RunID:             row.RunID,
			Sequence:          row.Sequence,
			Kind:              domain.Kind(row.Kind),
			Status:            row.Status,
			Summary:           row.Summary,
			ArtifactPublicID:  row.ArtifactPublicID,
			InputManifestHash: row.InputManifestHash,
			WorkspaceVersion:  row.WorkspaceVersion,
			CreatedAt:         row.CreatedAt,
		})
	}
	return latest.RunID, steps, nil
}
