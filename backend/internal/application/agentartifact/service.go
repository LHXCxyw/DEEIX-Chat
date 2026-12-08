// Package agentartifact 负责把执行器显式导出的内容落为不可变产物。
// 只有全部文件写入校验通过后才提交；任何失败都会清理暂存对象与草稿记录。
package agentartifact

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"path"
	"strings"

	appstorage "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/objectstorage"
	domain "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentartifact"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/objectstorage"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"github.com/google/uuid"
)

// Service 负责产物提交与读取，不负责决定哪些执行结果可以导出。
type Service struct {
	repo   repository.AgentArtifactRepository
	stores appstorage.Provider
}

func NewService(repo repository.AgentArtifactRepository, stores appstorage.Provider) *Service {
	return &Service{repo: repo, stores: stores}
}

// InputFile 是待导出文件的原始内容；路径与哈希由服务端重新计算校验。
type InputFile struct {
	RelativePath string
	Content      []byte
}

// CommitInput 描述一次显式导出；InputManifestHash 绑定本次执行使用的输入版本。
type CommitInput struct {
	OwnerUserID       uint
	WorkspaceID       uint
	SourceRunID       string
	OperationID       string
	Kind              domain.Kind
	InputManifestHash string
	ImageRef          string
	Files             []InputFile
}

// CreateCommitted 写入暂存对象并提交产物；失败时不留下可见产物。
func (s *Service) CreateCommitted(ctx context.Context, input CommitInput) (*domain.Artifact, error) {
	if s == nil || s.repo == nil || s.stores == nil {
		return nil, domain.ErrInvalid
	}
	if err := validateInput(input); err != nil {
		return nil, err
	}
	store, err := s.stores.Open(ctx)
	if err != nil {
		return nil, err
	}
	draft := domain.Artifact{
		PublicID:          newPublicID(),
		OwnerUserID:       input.OwnerUserID,
		WorkspaceID:       input.WorkspaceID,
		SourceRunID:       input.SourceRunID,
		OperationID:       input.OperationID,
		Kind:              input.Kind,
		InputManifestHash: input.InputManifestHash,
		ImageRef:          input.ImageRef,
	}
	created, err := s.repo.CreateDraft(ctx, draft)
	if err != nil {
		return nil, translateRepoError(err)
	}
	uploaded := make([]string, 0, len(input.Files))
	cleanup := func(cause error) (*domain.Artifact, error) {
		var cleanupErr error
		for _, key := range uploaded {
			cleanupErr = errors.Join(cleanupErr, store.Delete(context.WithoutCancel(ctx), key))
		}
		cleanupErr = errors.Join(cleanupErr, ignoreConflict(s.repo.DeleteDraft(context.WithoutCancel(ctx), input.OwnerUserID, created.PublicID)))
		if cleanupErr != nil {
			return nil, errors.Join(cause, cleanupErr)
		}
		return nil, cause
	}
	for _, file := range input.Files {
		key := objectKey(input.OwnerUserID, created.PublicID, file.RelativePath)
		digest := sha256.Sum256(file.Content)
		info, putErr := store.Put(ctx, key, bytes.NewReader(file.Content), objectstorage.PutOptions{
			SizeBytes:   int64(len(file.Content)),
			ContentType: contentMime(file.RelativePath),
		})
		if putErr != nil {
			return cleanup(putErr)
		}
		uploaded = append(uploaded, info.Key)
		record := domain.File{
			RelativePath: file.RelativePath,
			SizeBytes:    int64(len(file.Content)),
			SHA256:       hex.EncodeToString(digest[:]),
			MimeType:     info.ContentType,
			StorageKey:   info.Key,
		}
		if addErr := s.repo.AddFile(ctx, input.OwnerUserID, created.PublicID, record); addErr != nil {
			return cleanup(translateRepoError(addErr))
		}
	}
	committed, err := s.repo.Commit(ctx, input.OwnerUserID, created.PublicID)
	if err != nil {
		return cleanup(translateRepoError(err))
	}
	return committed, nil
}

// Get 返回产物元数据；未提交产物对外不可见。
func (s *Service) Get(ctx context.Context, ownerUserID uint, publicID string) (*domain.Artifact, error) {
	if s == nil || s.repo == nil {
		return nil, domain.ErrNotFound
	}
	artifact, err := s.repo.Get(ctx, ownerUserID, publicID)
	if err != nil {
		return nil, translateRepoError(err)
	}
	if artifact.Status != domain.Committed {
		return nil, domain.ErrNotFound
	}
	return artifact, nil
}

// Files 列出已提交产物的文件元数据；内容读取仍走 OpenFile。
func (s *Service) Files(ctx context.Context, ownerUserID uint, publicID string) ([]domain.File, error) {
	if _, err := s.Get(ctx, ownerUserID, publicID); err != nil {
		return nil, err
	}
	files, err := s.repo.ListFiles(ctx, ownerUserID, publicID)
	if err != nil {
		return nil, translateRepoError(err)
	}
	return files, nil
}

// OpenFile 只允许读取已提交产物，并拒绝越权与非法路径。
func (s *Service) OpenFile(ctx context.Context, ownerUserID uint, publicID string, relativePath string) (io.ReadCloser, domain.File, error) {
	artifact, err := s.repo.Get(ctx, ownerUserID, publicID)
	if err != nil {
		return nil, domain.File{}, translateRepoError(err)
	}
	if artifact.Status != domain.Committed {
		return nil, domain.File{}, domain.ErrNotFound
	}
	if _, err := domain.NormalizePath(relativePath); err != nil {
		return nil, domain.File{}, err
	}
	files, err := s.repo.ListFiles(ctx, ownerUserID, publicID)
	if err != nil {
		return nil, domain.File{}, translateRepoError(err)
	}
	for _, file := range files {
		if file.RelativePath != relativePath {
			continue
		}
		store, err := s.stores.Open(ctx)
		if err != nil {
			return nil, domain.File{}, err
		}
		reader, _, err := store.Open(ctx, file.StorageKey)
		if err != nil {
			return nil, domain.File{}, err
		}
		return reader, file, nil
	}
	return nil, domain.File{}, domain.ErrNotFound
}

func validateInput(input CommitInput) error {
	if input.OwnerUserID == 0 || input.WorkspaceID == 0 || strings.TrimSpace(input.SourceRunID) == "" || strings.TrimSpace(input.OperationID) == "" {
		return domain.ErrInvalid
	}
	if input.Kind != domain.KindCommandExport {
		return domain.ErrInvalid
	}
	if len(input.InputManifestHash) != sha256.Size*2 || input.InputManifestHash != strings.ToLower(input.InputManifestHash) {
		return domain.ErrInvalid
	}
	if len(input.ImageRef) > 256 || len(input.Files) == 0 || len(input.Files) > domain.MaxFiles {
		return domain.ErrInvalid
	}
	seen := make(map[string]bool, len(input.Files))
	var total int64
	for _, file := range input.Files {
		if _, err := domain.NormalizePath(file.RelativePath); err != nil {
			return err
		}
		if seen[file.RelativePath] {
			return domain.ErrInvalid
		}
		seen[file.RelativePath] = true
		if len(file.Content) == 0 || len(file.Content) > domain.MaxFileBytes {
			return domain.ErrInvalid
		}
		total += int64(len(file.Content))
		if total > domain.MaxTotalBytes {
			return domain.ErrInvalid
		}
	}
	return nil
}

func objectKey(ownerUserID uint, publicID string, relativePath string) string {
	ext := path.Ext(relativePath)
	if len(ext) > 16 || strings.ContainsAny(ext, "/\\:") {
		ext = ""
	}
	return fmt.Sprintf("artifact/%d/%s/%s%s", ownerUserID, publicID, strings.ReplaceAll(uuid.NewString(), "-", ""), ext)
}

func newPublicID() string { return strings.ReplaceAll(uuid.NewString(), "-", "") }

func contentMime(relativePath string) string {
	if value := mime.TypeByExtension(path.Ext(relativePath)); value != "" {
		return value
	}
	return "application/octet-stream"
}

func translateRepoError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return domain.ErrNotFound
	case errors.Is(err, repository.ErrConflict), errors.Is(err, repository.ErrDuplicate):
		return domain.ErrConflict
	case errors.Is(err, repository.ErrInvalidInput):
		return domain.ErrInvalid
	default:
		return err
	}
}

// ignoreConflict 允许清理草稿时把并发提交视为已完成。
func ignoreConflict(err error) error {
	if errors.Is(err, repository.ErrConflict) || errors.Is(err, domain.ErrConflict) {
		return nil
	}
	return err
}
