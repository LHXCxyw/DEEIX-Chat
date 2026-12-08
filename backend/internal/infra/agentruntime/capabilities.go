package agentruntime

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	port "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/agentruntime"
)

// checkCapabilities 校验守护进程是否具备受限执行所需的约束能力。
// Docker Engine 29 起移除了部分历史字段（如 CpuCfsQuota/CpuCfsPeriod），
// 因此字段缺失时按“新引擎默认支持”处理，只对显式 false 或 warnings 拒绝；
// 真实限额由创建容器时的参数与失败返回兜底。
func (d *Docker) checkCapabilities(ctx context.Context) error {
	data, err := d.capture(ctx, []string{"info", "--format", "{{json .}}"}, 256<<10)
	if err != nil {
		return errors.Join(port.ErrUnavailable, ctx.Err(), err)
	}
	var info map[string]any
	if json.Unmarshal(data, &info) != nil {
		return port.ErrUnavailable
	}
	if ostype, _ := info["OSType"].(string); strings.TrimSpace(ostype) != "linux" {
		return port.ErrUnavailable
	}
	switch warnings := info["Warnings"].(type) {
	case nil:
	case []any:
		if len(warnings) > 0 {
			return port.ErrUnavailable
		}
	case string:
		if strings.TrimSpace(warnings) != "" {
			return port.ErrUnavailable
		}
	default:
		return port.ErrUnavailable
	}
	for _, key := range []string{"MemoryLimit", "SwapLimit", "CpuCfsQuota", "CpuCfsPeriod", "PidsLimit"} {
		value, present := info[key]
		if !present {
			continue
		}
		flag, ok := value.(bool)
		if !ok || !flag {
			return port.ErrUnavailable
		}
	}
	return nil
}
