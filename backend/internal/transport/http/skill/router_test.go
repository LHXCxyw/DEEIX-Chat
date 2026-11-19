package skill

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/skill"
	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/transport/http/middleware"
	"github.com/gin-gonic/gin"
)

type routeSkillRepo struct {
	items []domainskill.Skill
}

func (r routeSkillRepo) ListSkills(context.Context, repository.SkillListFilter, int, int) ([]domainskill.Skill, int64, error) {
	return r.items, int64(len(r.items)), nil
}

func (r routeSkillRepo) GetSkill(context.Context, uint) (*domainskill.Skill, error) {
	return nil, repository.ErrNotFound
}

func (r routeSkillRepo) CreateSkill(context.Context, *domainskill.Skill) (*domainskill.Skill, error) {
	return nil, repository.ErrInvalidInput
}

func (r routeSkillRepo) PatchSkill(context.Context, uint, repository.SkillPatch) (*domainskill.Skill, error) {
	return nil, repository.ErrInvalidInput
}

func (r routeSkillRepo) DeleteSkill(context.Context, uint) error {
	return repository.ErrInvalidInput
}

func TestSkillMineRouteIsNotCapturedByVisibleDetailRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, uint(7))
		c.Next()
	})

	module := NewModule(NewHandler(appskill.NewService(routeSkillRepo{
		items: []domainskill.Skill{{
			ID:          1,
			Scope:       domainskill.ScopeUser,
			OwnerUserID: 7,
			Title:       "Review",
			Trigger:     "review",
			Markdown:    "private SKILL.md",
			Enabled:     true,
		}},
	})))
	module.RegisterRoutes(router.Group(""))

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/skills/mine", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected /skills/mine to return 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "private SKILL.md") {
		t.Fatalf("expected mine route to return full skill payload, got %s", recorder.Body.String())
	}
}

type routeImportRepo struct {
	routeSkillRepo
	snapshot    domainskill.ImportSnapshot
	source      domainskill.ImportSource
	previewHash string
}

func (r *routeImportRepo) SaveSkillImportSource(_ context.Context, source domainskill.ImportSource) error {
	r.source = source
	return nil
}

func (r *routeImportRepo) GetSkillImportSource(_ context.Context, owner uint, hash string) (*domainskill.ImportSource, error) {
	if owner != r.source.OwnerUserID || hash != r.source.TokenHash {
		return nil, repository.ErrNotFound
	}
	return &r.source, nil
}

func (r *routeImportRepo) SaveSkillImportPreview(_ context.Context, owner uint, sourceHash, previewHash string, snapshot domainskill.ImportSnapshot) error {
	if owner != r.source.OwnerUserID || sourceHash != r.source.TokenHash {
		return repository.ErrNotFound
	}
	r.snapshot, r.previewHash = snapshot, previewHash
	return nil
}

func (r *routeImportRepo) ConfirmSkillImport(_ context.Context, owner uint, hash string) (*domainskill.Skill, error) {
	if owner != r.source.OwnerUserID || hash != r.previewHash {
		return nil, repository.ErrNotFound
	}
	r.snapshot.Skill.ID = 42
	return &r.snapshot.Skill, nil
}

func (r *routeImportRepo) ListSkillFiles(_ context.Context, owner, id uint) ([]domainskill.File, error) {
	if owner != r.source.OwnerUserID || id != r.snapshot.Skill.ID {
		return nil, repository.ErrNotFound
	}
	return r.snapshot.Files, nil
}

func (r *routeImportRepo) GetSkillFile(ctx context.Context, owner, id uint, path string) (*domainskill.File, error) {
	files, err := r.ListSkillFiles(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if f.Path == path {
			return &f, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (r *routeImportRepo) ConfirmBuiltinSkillImport(ctx context.Context, owner uint, hash string) (*domainskill.Skill, error) {
	item, err := r.ConfirmSkillImport(ctx, owner, hash)
	if err != nil {
		return nil, err
	}
	item.Scope = domainskill.ScopeBuiltin
	item.OwnerUserID = 0
	return item, nil
}

func (r *routeImportRepo) ListBuiltinSkillFiles(_ context.Context, id uint) ([]domainskill.File, error) {
	if id != r.snapshot.Skill.ID {
		return nil, repository.ErrNotFound
	}
	return r.snapshot.Files, nil
}

func (r *routeImportRepo) GetBuiltinSkillFile(ctx context.Context, id uint, path string) (*domainskill.File, error) {
	files, err := r.ListBuiltinSkillFiles(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if f.Path == path {
			return &f, nil
		}
	}
	return nil, repository.ErrNotFound
}

func TestAdminBuiltinSkillImportRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	auth := router.Group("", func(c *gin.Context) {
		if c.GetHeader("Authorization") != "admin" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set(middleware.ContextKeyUserID, uint(7))
	})
	NewModule(NewHandler(appskill.NewService(&routeImportRepo{}))).RegisterAdminRoutes(auth.Group("/admin"))

	// 模拟 Windows 压缩工具产出的技能包：外层目录、反斜杠路径、无目录条目
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	for path, content := range map[string]string{
		`moss-image-prompt-enhancer\SKILL.md`:        "---\nname: moss-image-prompt-enhancer\ndescription: test\n---\n# body",
		`moss-image-prompt-enhancer\agents\a.yaml`:   "agent: true",
		`moss-image-prompt-enhancer\references\b.md`: "layout",
	} {
		w, err := zw.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	w, err := mw.CreateFormFile("file", "moss.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(archive.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	call := func(method, route, mime string, body io.Reader, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, route, body)
		req.Header.Set("Authorization", "admin")
		req.Header.Set("Content-Type", mime)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: %d, want %d; %s", method, route, res.Code, want, res.Body.String())
		}
		return res
	}

	const root = "/admin/skills"
	res := call("POST", root+"/imports", mw.FormDataContentType(), &form, 200)
	var source struct {
		Data appskill.ImportDiscovery `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &source); err != nil || len(source.Data.Token) != 64 ||
		strings.Join(source.Data.Paths, ",") != "moss-image-prompt-enhancer" {
		t.Fatalf("管理员暂存结果异常：%s，%v", res.Body.String(), err)
	}

	res = call("POST", root+"/imports/preview", "application/json",
		strings.NewReader(`{"token":"`+source.Data.Token+`","path":"moss-image-prompt-enhancer"}`), 200)
	var preview struct {
		Data struct {
			appskill.ImportTicket
			Skill SkillResponse `json:"skill"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &preview); err != nil || len(preview.Data.Token) != 64 ||
		preview.Data.Skill.Scope != domainskill.ScopeBuiltin || preview.Data.Skill.Trigger != "moss-image-prompt-enhancer" {
		t.Fatalf("管理员预览结果异常：%s，%v", res.Body.String(), err)
	}

	res = call("POST", root+"/imports/confirm", "application/json",
		strings.NewReader(`{"token":"`+preview.Data.Token+`"}`), 200)
	var confirmed struct {
		Data struct {
			Skill SkillResponse `json:"skill"`
		} `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &confirmed); err != nil || confirmed.Data.Skill.Scope != domainskill.ScopeBuiltin {
		t.Fatalf("管理员确认结果异常：%s，%v", res.Body.String(), err)
	}
}

func TestPersonalSkillImportRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	auth := router.Group("", func(c *gin.Context) {
		switch c.GetHeader("Authorization") {
		case "owner":
			c.Set(middleware.ContextKeyUserID, uint(7))
		case "other":
			c.Set(middleware.ContextKeyUserID, uint(8))
		default:
			c.AbortWithStatus(http.StatusUnauthorized)
		}
	})
	NewModule(NewHandler(appskill.NewService(&routeImportRepo{}))).RegisterRoutes(auth)
	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	for path, content := range map[string]string{"SKILL.md": "# Test", "nested/SKILL.md": "# Nested", "scripts/example.html": "<script>test</script>"} {
		w, err := zw.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	w, err := mw.CreateFormFile("file", "skill.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(archive.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	call := func(method, route, user, mime string, body io.Reader, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, route, body)
		req.Header.Set("Authorization", user)
		req.Header.Set("Content-Type", mime)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: %d, want %d; %s", method, route, res.Code, want, res.Body.String())
		}
		return res
	}
	const root = "/skills/mine"
	res := call("POST", root+"/imports", "owner", mw.FormDataContentType(), &form, 200)
	var source struct {
		Data appskill.ImportDiscovery `json:"data"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &source); err != nil || len(source.Data.Token) != 64 || source.Data.ExpiresAt.IsZero() || strings.Join(source.Data.Paths, ",") != ".,nested" {
		t.Fatalf("来源结果异常：%s，%v", res.Body.String(), err)
	}
	choose := func(path string) string {
		res := call("POST", root+"/imports/preview", "owner", "application/json", strings.NewReader(`{"token":"`+source.Data.Token+`","path":"`+path+`"}`), 200)
		var preview struct {
			Data struct {
				appskill.ImportTicket
				Path     string
				Files    []fileResponse
				Warnings []string
			} `json:"data"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &preview); err != nil || len(preview.Data.Token) != 64 || preview.Data.Path != path || !preview.Data.ExpiresAt.Equal(source.Data.ExpiresAt) || strings.Contains(res.Body.String(), "script>test") {
			t.Fatalf("预览结果异常：%s，%v", res.Body.String(), err)
		}
		if path == "." && (len(preview.Data.Files) != 1 || !preview.Data.Files[0].IsText || len(preview.Data.Warnings) == 0) {
			t.Fatalf("根技能错误：%s", res.Body.String())
		}
		return `{"token":"` + preview.Data.Token + `"}`
	}
	old := choose("nested")
	confirmation := choose(".")
	call("POST", root+"/imports/confirm", "owner", "application/json", strings.NewReader(old), 404)
	call("POST", root+"/imports/confirm", "other", "application/json", strings.NewReader(confirmation), 404)
	call("POST", root+"/imports/confirm", "owner", "application/json", strings.NewReader(confirmation), 200)
	call("POST", root+"/imports/confirm", "owner", "application/json", strings.NewReader(confirmation), 200)
	call("GET", root+"/42/files", "", "", nil, 401)
	call("GET", root+"/42/files", "other", "", nil, 404)
	call("GET", root+"/42/files", "owner", "", nil, 200)
	download := root + "/42/files/download?path=scripts%2Fexample.html"
	call("GET", download, "other", "", nil, 404)
	res = call("GET", download, "owner", "", nil, 200)
	if res.Header().Get("X-Content-Type-Options") != "nosniff" || res.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(res.Header().Get("Content-Disposition"), "attachment;") || res.Body.String() != "<script>test</script>" {
		t.Fatalf("下载结果异常：%v %q", res.Header(), res.Body.String())
	}
}
