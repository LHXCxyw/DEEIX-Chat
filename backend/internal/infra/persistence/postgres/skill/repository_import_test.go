package skill

import (
	"context"
	"errors"
	"testing"
	"time"

	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestPersonalSkillImportRepository(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:skill_import?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&models.User{}, &models.Skill{}, &models.SkillFile{}, &models.SkillImportSnapshot{}, &models.ConversationProjectSkill{}); err != nil {
		t.Fatal(err)
	}
	for _, u := range []models.User{{PublicID: "u_owner", Username: "owner"}, {PublicID: "u_other", Username: "other"}} {
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx, repo := context.Background(), NewRepo(db)
	now := time.Now()
	stage := func(token string) {
		t.Helper()
		if err := repo.SaveSkillImportSource(ctx, domainskill.ImportSource{OwnerUserID: 1, TokenHash: token, ExpiresAt: now.Add(time.Minute), Archive: []byte("same-archive"), Paths: []string{"."}}); err != nil {
			t.Fatal(err)
		}
	}
	stage("oldest")
	stage("older")
	stage("current")
	if _, err := repo.GetSkillImportSource(ctx, 1, "oldest"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("最旧暂存未清理：%v", err)
	}
	if _, err := repo.GetSkillImportSource(ctx, 1, "older"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetSkillImportSource(ctx, 2, "current"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("跨用户暂存：%v", err)
	}
	source, err := repo.GetSkillImportSource(ctx, 1, "current")
	if err != nil || string(source.Archive) != "same-archive" {
		t.Fatalf("原始归档未保留：%v", err)
	}
	snapshot := domainskill.ImportSnapshot{Skill: domainskill.Skill{Title: "Test", Trigger: "test", Markdown: "# Skill", Enabled: true}, Files: []domainskill.File{{Path: "binary", Content: []byte{0}}, {Path: "script.sh", Content: []byte("#!/bin/sh\n")}}}
	preview := func(source, token string) {
		t.Helper()
		if err := repo.SaveSkillImportPreview(ctx, 1, source, token, snapshot); err != nil {
			t.Fatal(err)
		}
	}
	preview("current", "first")
	preview("current", "selected")
	if _, err := repo.ConfirmSkillImport(ctx, 1, "first"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("旧的候选令牌仍有效：%v", err)
	}
	if _, err := repo.ConfirmSkillImport(ctx, 2, "selected"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("跨用户确认：%v", err)
	}
	type result struct {
		item *domainskill.Skill
		err  error
	}
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() { item, err := repo.ConfirmSkillImport(ctx, 1, "selected"); results <- result{item, err} }()
	}
	a, b := <-results, <-results
	if a.err != nil || b.err != nil || a.item.ID != b.item.ID {
		t.Fatalf("并行幂等确认：%+v %+v", a, b)
	}
	id := a.item.ID
	var receipt models.SkillImportSnapshot
	if err := db.Where("preview_hash = ?", "selected").Take(&receipt).Error; err != nil || receipt.Archive != nil || receipt.Payload != nil || receipt.InstalledSkillID != id {
		t.Fatalf("回执仍保留归档或未保存结果：%v", err)
	}
	files, err := repo.ListSkillFiles(ctx, 1, id)
	if err != nil || len(files) != 2 || files[0].IsText || !files[1].IsText || files[1].Content != nil {
		t.Fatalf("文件元数据：%+v %v", files, err)
	}
	if _, err := repo.ListSkillFiles(ctx, 2, id); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("跨用户列表：%v", err)
	}
	if _, err := repo.GetSkillFile(ctx, 2, id, "script.sh"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("跨用户下载：%v", err)
	}
	file, err := repo.GetSkillFile(ctx, 1, id, "script.sh")
	if err != nil || string(file.Content) != "#!/bin/sh\n" {
		t.Fatalf("脚本原字节未保留：%v", err)
	}
	preview("older", "conflict")
	if _, err := repo.ConfirmSkillImport(ctx, 1, "conflict"); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("同名冲突：%v", err)
	}
	if err := db.Model(&models.SkillFile{}).Where("skill_id = ? AND path = ?", id, "script.sh").Update("size_bytes", domainskill.MaxUserResourceBytes).Error; err != nil {
		t.Fatal(err)
	}
	snapshot.Skill.Trigger = "quota"
	preview("older", "quota")
	if _, err := repo.ConfirmSkillImport(ctx, 1, "quota"); !errors.Is(err, repository.ErrSkillResourceQuota) {
		t.Fatalf("配额：%v", err)
	}
	var n int64
	if err := db.Model(&models.Skill{}).Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("配额失败未回滚：%d %v", n, err)
	}
	if err := repo.DeleteSkill(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.SkillFile{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("资源未清理：%d %v", n, err)
	}
	installed, err := repo.ConfirmSkillImport(ctx, 1, "quota")
	if err != nil {
		t.Fatalf("删除后未释放配额：%v", err)
	}
	stage("expires")
	preview("expires", "expires-preview")
	if err := db.Model(&models.SkillImportSnapshot{}).Where("token_hash = ?", "expires").Update("expires_at", now.Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ConfirmSkillImport(ctx, 1, "expires-preview"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("过期确认成功：%v", err)
	}
	if err := repo.CleanupExpiredSkillImports(ctx, now); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.SkillImportSnapshot{}).Where("token_hash = ?", "expires").Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("过期记录未清除：%d %v", n, err)
	}
	if _, err := repo.GetSkill(ctx, installed.ID); err != nil {
		t.Fatalf("清理影响安装结果：%v", err)
	}
}
