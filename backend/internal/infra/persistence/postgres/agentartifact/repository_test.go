package agentartifact

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	domain "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentartifact"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/schema"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestRepositorySQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	testRepository(t, db)
}

func TestRepositoryPostgres(t *testing.T) {
	dsn := os.Getenv("DEEIX_TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("未设置 DEEIX_TEST_DATABASE_DSN，跳过PostgreSQL集成测试")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	name := fmt.Sprintf("agent_artifact_test_%d", time.Now().UnixNano())
	if err := db.Exec("CREATE SCHEMA " + name).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Exec("SET search_path TO public").Error
		_ = db.Exec("DROP SCHEMA " + name + " CASCADE").Error
	})
	if err := db.Exec("SET search_path TO " + name).Error; err != nil {
		t.Fatal(err)
	}
	testRepository(t, db)
}

func testRepository(t *testing.T, db *gorm.DB) {
	t.Helper()
	registered := false
	for _, model := range schema.Models() {
		if _, ok := model.(*models.AgentArtifact); ok {
			registered = true
		}
	}
	if !registered {
		t.Fatal("产物模型未注册")
	}
	if err := db.AutoMigrate(&models.AgentArtifact{}, &models.AgentArtifactFile{}); err != nil {
		t.Fatal(err)
	}
	repo := NewRepo(db)
	ctx := context.Background()
	manifest := strings.Repeat("a", 64)
	draft := domain.Artifact{
		PublicID:          "artifact-test-1",
		OwnerUserID:       7,
		WorkspaceID:       11,
		SourceRunID:       "run-1",
		OperationID:       "command-1",
		Kind:              domain.KindCommandExport,
		InputManifestHash: manifest,
	}
	created, err := repo.CreateDraft(ctx, draft)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != domain.Staging {
		t.Fatalf("草稿状态错误：%s", created.Status)
	}
	files := []domain.File{
		{RelativePath: "dist/app.js", SizeBytes: 9, SHA256: strings.Repeat("b", 64), MimeType: "text/javascript", StorageKey: "artifact/7/artifact-test-1/k1.js"},
		{RelativePath: "report.json", SizeBytes: 6, SHA256: strings.Repeat("c", 64), MimeType: "application/json", StorageKey: "artifact/7/artifact-test-1/k2.json"},
	}
	for _, file := range files {
		if err := repo.AddFile(ctx, 7, draft.PublicID, file); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.Commit(ctx, 8, draft.PublicID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("跨用户提交应返回不存在，实际：%v", err)
	}
	committed, err := repo.Commit(ctx, 7, draft.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	if committed.Status != domain.Committed || committed.FileCount != 2 || committed.TotalBytes != 15 {
		t.Fatalf("提交结果错误：%+v", committed)
	}
	if err := repo.AddFile(ctx, 7, draft.PublicID, domain.File{RelativePath: "late.txt", SizeBytes: 1, SHA256: strings.Repeat("d", 64), StorageKey: "artifact/7/artifact-test-1/k3.txt"}); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("已提交产物仍可追加文件：%v", err)
	}
	if _, err := repo.Commit(ctx, 7, draft.PublicID); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("重复提交未被拒绝：%v", err)
	}
	if err := repo.DeleteDraft(ctx, 7, draft.PublicID); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("已提交产物被删除：%v", err)
	}
	listed, err := repo.ListFiles(ctx, 7, draft.PublicID)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].RelativePath != "dist/app.js" || listed[1].RelativePath != "report.json" {
		t.Fatalf("文件顺序错误：%+v", listed)
	}
	if _, err := repo.Get(ctx, 8, draft.PublicID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("跨用户读取未被拒绝：%v", err)
	}
	// 草稿可删除，且删除后不再可见。
	draft2 := draft
	draft2.PublicID = "artifact-test-2"
	if _, err := repo.CreateDraft(ctx, draft2); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteDraft(ctx, 7, draft2.PublicID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Get(ctx, 7, draft2.PublicID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("已删除草稿仍可读取：%v", err)
	}
}
