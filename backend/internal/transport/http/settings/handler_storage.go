package settings

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	portobjectstorage "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/objectstorage"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/response"
	"github.com/gin-gonic/gin"
)

// StorageTestResponse 是存储连接自检结果；失败时 detail 给出具体原因。
type StorageTestResponse struct {
	OK          bool   `json:"ok"`
	Backend     string `json:"backend"`
	DirectLinks bool   `json:"directLinks"`
	Detail      string `json:"detail,omitempty"`
}

const storageProbeContent = "deeix-chat storage probe"

// storageProbeTimeout 限制自检总耗时：对象存储或前置网关无响应时快速失败，
// 而不是让管理员等满中间层的 100 秒超时。
const storageProbeTimeout = 20 * time.Second

// storageProbeErrorDetail 在原始错误后追加可操作的提示，避免管理员对着 DNS 报错猜配置。
func storageProbeErrorDetail(err error) string {
	detail := err.Error()
	if strings.Contains(detail, "no such host") {
		return detail + "（提示：使用自定义域名或加速域名时，bucket 通常不能作为子域名解析，请开启 Path-style 访问）"
	}
	return detail
}

// TestStorage 对当前生效的存储配置执行一次写入、读取、删除自检。
// 保存设置后调用即可验证凭据、endpoint 与 bucket 是否真的可用。
func (h *Handler) TestStorage(c *gin.Context) {
	cfg := h.runtime.Snapshot()
	result := StorageTestResponse{
		Backend: strings.TrimSpace(cfg.StorageBackend),
		DirectLinks: strings.EqualFold(strings.TrimSpace(cfg.StorageBackend), "s3") &&
			(strings.TrimSpace(cfg.StorageS3PublicBaseURL) != "" || strings.TrimSpace(cfg.StorageS3Endpoint) != ""),
	}
	if h.objectStorage == nil {
		result.Detail = "存储服务未初始化"
		response.Success(c, result)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), storageProbeTimeout)
	defer cancel()
	store, err := h.objectStorage.Open(ctx)
	if err != nil {
		result.Detail = err.Error()
		response.Success(c, result)
		return
	}

	key := fmt.Sprintf("__healthcheck__/%d.txt", time.Now().UnixNano())
	if _, err = store.Put(ctx, key, bytes.NewReader([]byte(storageProbeContent)), portobjectstorage.PutOptions{
		SizeBytes:   int64(len(storageProbeContent)),
		ContentType: "text/plain",
	}); err != nil {
		result.Detail = "写入失败：" + storageProbeErrorDetail(err)
		response.Success(c, result)
		return
	}
	defer func() { _ = store.Delete(ctx, key) }()

	reader, _, err := store.Open(ctx, key)
	if err != nil {
		result.Detail = "读取失败：" + storageProbeErrorDetail(err)
		response.Success(c, result)
		return
	}
	defer reader.Close() //nolint:errcheck
	body, err := io.ReadAll(io.LimitReader(reader, 1024))
	if err != nil {
		result.Detail = "读取失败：" + err.Error()
		response.Success(c, result)
		return
	}
	if string(body) != storageProbeContent {
		result.Detail = "读取内容与写入不一致"
		response.Success(c, result)
		return
	}
	if !result.DirectLinks {
		result.Detail = "后端可用，但未配置 S3 对外地址，媒体直链不会启用"
	}
	result.OK = true
	response.Success(c, result)
}
