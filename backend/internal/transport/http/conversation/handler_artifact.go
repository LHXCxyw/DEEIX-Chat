package conversation

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"

	appconversation "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/conversation"
	domainartifact "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentartifact"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/agentruntime"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/response"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/transport/http/middleware"
	"github.com/gin-gonic/gin"
)

// DownloadArtifactFile godoc
// @Summary 下载执行产物内的单个文件
// @Description 仅允许产物归属用户下载已提交产物中的文件；路径必须为产物内相对路径。
// @Tags chat
// @Produce octet-stream
// @Security BearerAuth
// @Param public_id path string true "产物公开 ID"
// @Param path query string true "产物内相对路径"
// @Success 200 {file} file
// @Failure 400 {object} ErrorDoc
// @Failure 404 {object} ErrorDoc
// @Failure 503 {object} ErrorDoc
// @Router /artifacts/{public_id}/file [get]
func (h *Handler) DownloadArtifactFile(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("public_id")
	relativePath := c.Query("path")
	reader, file, err := h.service.OpenArtifactFile(c.Request.Context(), userID, publicID, relativePath)
	if err != nil {
		switch {
		case errors.Is(err, appconversation.ErrArtifactNotFound):
			response.ErrorFrom(c, http.StatusNotFound, err)
		case errors.Is(err, domainartifact.ErrInvalid):
			response.ErrorFrom(c, http.StatusBadRequest, err)
		case errors.Is(err, agentruntime.ErrUnavailable):
			response.ErrorFrom(c, http.StatusServiceUnavailable, err)
		default:
			response.InternalError(c, err)
		}
		return
	}
	defer reader.Close() //nolint:errcheck

	name := path.Base(file.RelativePath)
	contentType := file.MimeType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Content-Type", contentType)
	if disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name}); disposition != "" {
		c.Header("Content-Disposition", disposition)
	}
	c.Header("Content-Length", strconv.FormatInt(file.SizeBytes, 10))
	c.Header("Cache-Control", "private, no-store")
	c.Status(http.StatusOK)
	if _, err := io.Copy(c.Writer, reader); err != nil {
		// 客户端中断下载时无法再写错误响应，直接结束。
		return
	}
}
