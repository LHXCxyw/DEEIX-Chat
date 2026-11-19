package skill

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"

	appskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/skill"
	domainskill "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/skill"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/response"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/transport/http/middleware"
	"github.com/gin-gonic/gin"
)

type fileResponse struct {
	Path            string `json:"path"`
	SizeBytes       int64  `json:"sizeBytes"`
	LegacySizeBytes *int64 `json:"size_bytes,omitempty"`
	IsText          bool   `json:"isText"`
}

func toFileResponses(files []domainskill.File) []fileResponse {
	out := make([]fileResponse, 0, len(files))
	for _, file := range files {
		out = append(out, fileResponse{Path: file.Path, SizeBytes: file.SizeBytes, IsText: file.IsText})
	}
	return out
}

// StageMySkillImport 接受 ZIP multipart 或 GitHub 地址 JSON。
func (h *Handler) StageMySkillImport(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx, owner := c.Request.Context(), middleware.MustUserID(c)
	var discovery *appskill.ImportDiscovery
	var err error
	mediaType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	switch mediaType {
	case "multipart/form-data":
		const maxBody = appskill.MaxImportZIPBytes + (64 << 10)
		if c.Request.ContentLength > maxBody {
			response.ErrorFrom(c, http.StatusRequestEntityTooLarge, appskill.ErrImportTooLarge)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
		var zipData []byte
		zipData, err = readImportMultipart(c.Request)
		if err == nil {
			discovery, err = h.service.StageZIP(ctx, owner, zipData)
		}
	case "application/json":
		var req struct {
			URL  string `json:"url" binding:"required"`
			Ref  string `json:"ref"`
			Path string `json:"path"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
		if bindErr := c.ShouldBindJSON(&req); bindErr != nil {
			response.InvalidRequestBody(c, bindErr)
			return
		}
		discovery, err = h.service.StageGitHub(ctx, owner, req.URL, req.Ref, req.Path)
	default:
		response.ErrorFrom(c, http.StatusUnsupportedMediaType, appskill.ErrInvalidSkill)
		return
	}
	if err != nil {
		writeSkillError(c, err)
		return
	}
	response.Success(c, discovery)
}

func (h *Handler) PreviewMySkillImport(c *gin.Context) {
	previewSkillImport(c, func(ctx context.Context, actor uint, token, selected string) (*appskill.ImportPreview, error) {
		return h.service.PreviewImport(ctx, actor, token, selected)
	})
}

// StageAdminSkillImport 接收管理员上传的 ZIP 技能包，安装目标为全局内置技能。
func (h *Handler) StageAdminSkillImport(c *gin.Context) {
	h.stageZIPImport(c)
}

// PreviewAdminSkillImport 预览管理员技能包（安装目标为内置技能）。
func (h *Handler) PreviewAdminSkillImport(c *gin.Context) {
	previewSkillImport(c, func(ctx context.Context, actor uint, token, selected string) (*appskill.ImportPreview, error) {
		return h.service.PreviewBuiltinImport(ctx, actor, token, selected)
	})
}

// ConfirmAdminSkillImport 确认安装内置技能。
func (h *Handler) ConfirmAdminSkillImport(c *gin.Context) {
	confirmSkillImport(c, func(ctx context.Context, actor uint, token string) (*domainskill.Skill, error) {
		return h.service.ConfirmBuiltinImport(ctx, actor, token)
	})
}

// ListAdminSkillFiles 返回内置技能的资源清单。
func (h *Handler) ListAdminSkillFiles(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, ok := idParam(c)
	if !ok {
		return
	}
	files, err := h.service.ListBuiltinFiles(c.Request.Context(), id)
	if err != nil {
		writeSkillError(c, err)
		return
	}
	response.Success(c, gin.H{"files": toFileResponses(files)})
}

// DownloadAdminSkillFile 下载内置技能的单个资源文件。
func (h *Handler) DownloadAdminSkillFile(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, ok := idParam(c)
	if !ok {
		return
	}
	file, err := h.service.GetBuiltinFile(c.Request.Context(), id, c.Query("path"))
	if err != nil {
		writeSkillError(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(file.Path)}))
	c.Data(http.StatusOK, "application/octet-stream", file.Content)
}

// stageZIPImport 处理 multipart ZIP 上传并暂存导入来源。
func (h *Handler) stageZIPImport(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx, owner := c.Request.Context(), middleware.MustUserID(c)
	mediaType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if mediaType != "multipart/form-data" {
		response.ErrorFrom(c, http.StatusUnsupportedMediaType, appskill.ErrInvalidSkill)
		return
	}
	const maxBody = appskill.MaxImportZIPBytes + (64 << 10)
	if c.Request.ContentLength > maxBody {
		response.ErrorFrom(c, http.StatusRequestEntityTooLarge, appskill.ErrImportTooLarge)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	zipData, err := readImportMultipart(c.Request)
	if err != nil {
		writeSkillError(c, err)
		return
	}
	discovery, err := h.service.StageZIP(ctx, owner, zipData)
	if err != nil {
		writeSkillError(c, err)
		return
	}
	response.Success(c, discovery)
}

// previewSkillImport 解析预览请求并返回统一的预览结构。
func previewSkillImport(
	c *gin.Context,
	preview func(context.Context, uint, string, string) (*appskill.ImportPreview, error),
) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		Token string `json:"token" binding:"required"`
		Path  string `json:"path" binding:"required"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	result, err := preview(c.Request.Context(), middleware.MustUserID(c), req.Token, req.Path)
	if err != nil {
		writeSkillError(c, err)
		return
	}
	response.Success(c, struct {
		appskill.ImportTicket
		Path     string         `json:"path"`
		Skill    SkillResponse  `json:"skill"`
		Files    []fileResponse `json:"files"`
		Warnings []string       `json:"warnings,omitempty"`
	}{result.ImportTicket, result.Path, toSkillResponse(result.Skill), toFileResponses(result.Files), result.Warnings})
}

// confirmSkillImport 解析确认请求并把快照安装为技能。
func confirmSkillImport(
	c *gin.Context,
	confirm func(context.Context, uint, string) (*domainskill.Skill, error),
) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		Token string `json:"token" binding:"required"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	item, err := confirm(c.Request.Context(), middleware.MustUserID(c), req.Token)
	if err != nil {
		writeSkillError(c, err)
		return
	}
	response.Success(c, SkillDataResponse{Skill: toSkillResponse(*item)})
}

func readImportMultipart(req *http.Request) ([]byte, error) {
	reader, err := req.MultipartReader()
	if err != nil {
		return nil, appskill.ErrInvalidSkill
	}
	part, err := reader.NextRawPart()
	if err != nil {
		return nil, importUploadError(err)
	}
	if part.FormName() != "file" || part.FileName() == "" {
		return nil, appskill.ErrInvalidSkill
	}
	data, err := io.ReadAll(io.LimitReader(part, appskill.MaxImportZIPBytes+1))
	if err != nil {
		return nil, importUploadError(err)
	}
	if len(data) > appskill.MaxImportZIPBytes {
		return nil, appskill.ErrImportTooLarge
	}
	if _, err := reader.NextRawPart(); err != io.EOF {
		return nil, importUploadError(err)
	}
	return data, nil
}

func importUploadError(err error) error {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return err
	}
	return appskill.ErrInvalidSkill
}

func (h *Handler) ConfirmMySkillImport(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		Token string `json:"token" binding:"required"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	item, err := h.service.ConfirmImport(c.Request.Context(), middleware.MustUserID(c), req.Token)
	if err != nil {
		writeSkillError(c, err)
		return
	}
	response.Success(c, SkillDataResponse{Skill: toSkillResponse(*item)})
}

func (h *Handler) ListMySkillFiles(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, ok := idParam(c)
	if !ok {
		return
	}
	files, err := h.service.ListFiles(c.Request.Context(), middleware.MustUserID(c), id)
	if err != nil {
		writeSkillError(c, err)
		return
	}
	metadata := toFileResponses(files)
	for i := range metadata {
		metadata[i].LegacySizeBytes = &metadata[i].SizeBytes
	}
	response.Success(c, gin.H{"files": metadata})
}

func (h *Handler) DownloadMySkillFile(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, ok := idParam(c)
	if !ok {
		return
	}
	file, err := h.service.GetFile(c.Request.Context(), middleware.MustUserID(c), id, c.Query("path"))
	if err != nil {
		writeSkillError(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(file.Path)}))
	c.Data(http.StatusOK, "application/octet-stream", file.Content)
}
