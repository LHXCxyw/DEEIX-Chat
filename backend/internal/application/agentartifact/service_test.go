package agentartifact

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"
	"time"

	domain "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentartifact"
	port "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/objectstorage"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

func sha256HexValue(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return hex.EncodeToString(sum[:])
}

// memStore 用内存对象模拟对象存储，并可制造写入失败。
type memStore struct {
	mu       sync.Mutex
	objects  map[string][]byte
	failPut  int
	putCount int
}

func newMemStore() *memStore { return &memStore{objects: map[string][]byte{}, failPut: -1} }

func (s *memStore) Put(_ context.Context, key string, body io.Reader, _ port.PutOptions) (port.ObjectInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failPut >= 0 && s.putCount >= s.failPut {
		return port.ObjectInfo{}, errors.New("模拟写入失败")
	}
	s.putCount++
	data, err := io.ReadAll(body)
	if err != nil {
		return port.ObjectInfo{}, err
	}
	s.objects[key] = data
	return port.ObjectInfo{Key: key, SizeBytes: int64(len(data)), ContentType: "text/plain", ModTime: time.Now()}, nil
}

func (s *memStore) Open(_ context.Context, key string) (io.ReadCloser, port.ObjectInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, ok := s.objects[key]
	if !ok {
		return nil, port.ObjectInfo{}, port.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), port.ObjectInfo{Key: key, SizeBytes: int64(len(data))}, nil
}

func (s *memStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

func (s *memStore) Materialize(context.Context, string) (string, func(), error) {
	return "", func() {}, errors.New("unsupported")
}

func (s *memStore) PresignGet(context.Context, string, time.Duration) (string, error) {
	return "", port.ErrPresignUnsupported
}

func (s *memStore) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.objects)
}

type memProvider struct{ store *memStore }

func (p memProvider) Open(context.Context) (port.Store, error) { return p.store, nil }

// fakeRepo 用内存记录模拟产物仓储，避免本地测试依赖 CGO sqlite。
type fakeRepo struct {
	mu        sync.Mutex
	artifacts map[string]*domain.Artifact
	files     map[string][]domain.File
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{artifacts: map[string]*domain.Artifact{}, files: map[string][]domain.File{}}
}

func repoKey(owner uint, publicID string) string { return fmt.Sprintf("%d:%s", owner, publicID) }

func (r *fakeRepo) CreateDraft(_ context.Context, artifact domain.Artifact) (*domain.Artifact, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := repoKey(artifact.OwnerUserID, artifact.PublicID)
	if _, exists := r.artifacts[key]; exists {
		return nil, repository.ErrDuplicate
	}
	artifact.Status = domain.Staging
	item := artifact
	r.artifacts[key] = &item
	return &item, nil
}

func (r *fakeRepo) AddFile(_ context.Context, owner uint, publicID string, file domain.File) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := repoKey(owner, publicID)
	artifact, ok := r.artifacts[key]
	if !ok {
		return repository.ErrNotFound
	}
	if artifact.Status != domain.Staging {
		return repository.ErrConflict
	}
	for _, existing := range r.files[key] {
		if existing.RelativePath == file.RelativePath {
			return repository.ErrDuplicate
		}
	}
	r.files[key] = append(r.files[key], file)
	return nil
}

func (r *fakeRepo) Commit(_ context.Context, owner uint, publicID string) (*domain.Artifact, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := repoKey(owner, publicID)
	artifact, ok := r.artifacts[key]
	if !ok {
		return nil, repository.ErrNotFound
	}
	if artifact.Status != domain.Staging {
		return nil, repository.ErrConflict
	}
	var total int64
	for _, file := range r.files[key] {
		total += file.SizeBytes
	}
	if len(r.files[key]) == 0 {
		return nil, domain.ErrInvalid
	}
	artifact.Status = domain.Committed
	artifact.FileCount = len(r.files[key])
	artifact.TotalBytes = total
	item := *artifact
	return &item, nil
}

func (r *fakeRepo) Get(_ context.Context, owner uint, publicID string) (*domain.Artifact, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	artifact, ok := r.artifacts[repoKey(owner, publicID)]
	if !ok {
		return nil, repository.ErrNotFound
	}
	item := *artifact
	return &item, nil
}

func (r *fakeRepo) ListFiles(_ context.Context, owner uint, publicID string) ([]domain.File, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := repoKey(owner, publicID)
	if _, ok := r.artifacts[key]; !ok {
		return nil, repository.ErrNotFound
	}
	return append([]domain.File(nil), r.files[key]...), nil
}

func (r *fakeRepo) DeleteDraft(_ context.Context, owner uint, publicID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := repoKey(owner, publicID)
	artifact, ok := r.artifacts[key]
	if !ok {
		return repository.ErrNotFound
	}
	if artifact.Status != domain.Staging {
		return repository.ErrConflict
	}
	delete(r.artifacts, key)
	delete(r.files, key)
	return nil
}

func (r *fakeRepo) artifactCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.artifacts)
}

func newTestService() (*Service, *memStore, *fakeRepo) {
	store := newMemStore()
	repo := newFakeRepo()
	return NewService(repo, memProvider{store: store}), store, repo
}

func manifestHash(t *testing.T) string {
	t.Helper()
	hash, err := domain.ManifestHash([]domain.ManifestFile{{Path: "src/main.go", Version: 3, SHA256: sha256HexValue("e")}})
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

func TestCreateCommittedWritesAndCommits(t *testing.T) {
	service, store, repo := newTestService()
	ctx := context.Background()
	artifact, err := service.CreateCommitted(ctx, CommitInput{
		OwnerUserID:       5,
		WorkspaceID:       9,
		SourceRunID:       "run-9",
		OperationID:       "command-9",
		Kind:              domain.KindCommandExport,
		InputManifestHash: manifestHash(t),
		ImageRef:          "sha256:" + sha256HexValue("f"),
		Files:             []InputFile{{RelativePath: "dist/app.js", Content: []byte("console.log(1)")}, {RelativePath: "report.json", Content: []byte("{}")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if artifact.Status != domain.Committed || artifact.FileCount != 2 || artifact.TotalBytes != int64(len("console.log(1)")+len("{}")) {
		t.Fatalf("产物未正确提交：%+v", artifact)
	}
	if store.count() != 2 || repo.artifactCount() != 1 {
		t.Fatalf("写入数量错误：objects=%d artifacts=%d", store.count(), repo.artifactCount())
	}
	reader, file, err := service.OpenFile(ctx, 5, artifact.PublicID, "dist/app.js")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil || string(data) != "console.log(1)" {
		t.Fatalf("读取内容错误：%q err=%v", data, err)
	}
	if file.SHA256 == "" || file.SizeBytes != int64(len("console.log(1)")) {
		t.Fatalf("文件元数据错误：%+v", file)
	}
	if _, _, err := service.OpenFile(ctx, 6, artifact.PublicID, "dist/app.js"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("跨用户读取未被拒绝：%v", err)
	}
	if _, _, err := service.OpenFile(ctx, 5, artifact.PublicID, "../secret"); err == nil {
		t.Fatal("非法路径未被拒绝")
	}
}

func TestOpenFileRejectsDraft(t *testing.T) {
	service, _, repo := newTestService()
	ctx := context.Background()
	draft, err := repo.CreateDraft(ctx, domain.Artifact{
		PublicID:          "draft-1",
		OwnerUserID:       5,
		WorkspaceID:       9,
		SourceRunID:       "run-9",
		OperationID:       "command-9",
		Kind:              domain.KindCommandExport,
		InputManifestHash: manifestHash(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.OpenFile(ctx, 5, draft.PublicID, "dist/app.js"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("草稿被当作已提交产物读取：%v", err)
	}
}

func TestCreateCommittedCleansUpOnPutFailure(t *testing.T) {
	service, store, repo := newTestService()
	store.failPut = 1
	_, err := service.CreateCommitted(context.Background(), CommitInput{
		OwnerUserID:       5,
		WorkspaceID:       9,
		SourceRunID:       "run-9",
		OperationID:       "command-9",
		Kind:              domain.KindCommandExport,
		InputManifestHash: manifestHash(t),
		Files:             []InputFile{{RelativePath: "a.txt", Content: []byte("a")}, {RelativePath: "b.txt", Content: []byte("b")}},
	})
	if err == nil {
		t.Fatal("写入失败未被上报")
	}
	if store.count() != 0 || repo.artifactCount() != 0 {
		t.Fatalf("失败后残留：objects=%d artifacts=%d", store.count(), repo.artifactCount())
	}
}

func TestCreateCommittedRejectsInvalidInputWithoutSideEffects(t *testing.T) {
	service, store, repo := newTestService()
	cases := []CommitInput{
		{OwnerUserID: 5, WorkspaceID: 9, SourceRunID: "run", OperationID: "op", Kind: domain.KindCommandExport, InputManifestHash: manifestHash(t), Files: []InputFile{{RelativePath: "../escape.txt", Content: []byte("x")}}},
		{OwnerUserID: 5, WorkspaceID: 9, SourceRunID: "run", OperationID: "op", Kind: "unknown", InputManifestHash: manifestHash(t), Files: []InputFile{{RelativePath: "ok.txt", Content: []byte("x")}}},
		{OwnerUserID: 5, WorkspaceID: 9, SourceRunID: "run", OperationID: "op", Kind: domain.KindCommandExport, InputManifestHash: "short", Files: []InputFile{{RelativePath: "ok.txt", Content: []byte("x")}}},
		{OwnerUserID: 5, WorkspaceID: 9, SourceRunID: "run", OperationID: "op", Kind: domain.KindCommandExport, InputManifestHash: manifestHash(t), Files: []InputFile{}},
	}
	for _, input := range cases {
		if _, err := service.CreateCommitted(context.Background(), input); !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("非法输入未被拒绝：%v", err)
		}
	}
	if store.count() != 0 || repo.artifactCount() != 0 {
		t.Fatalf("非法输入产生副作用：objects=%d artifacts=%d", store.count(), repo.artifactCount())
	}
}
