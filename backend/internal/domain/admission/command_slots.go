package admission

import (
	runtime "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/agentruntime"
	"time"
)

// CommandSlotSnapshot 仅供受信控制平面使用，禁止直接序列化到 HTTP。
type CommandSlotSnapshot struct {
	Identity            runtime.ContainerIdentity `json:"-" gorm:"embedded;embeddedPrefix:container_"`
	OperationRunID      string
	Slot                int
	OwnerUserID         uint
	OperationID         string
	Token               string `json:"-"`
	LeaseUntil          time.Time
	OperationStatus     string
	OperationRevision   uint64
	OperationLeaseUntil *time.Time
	OperationLeaseOwner string `json:"-"`
}

// ReclaimableCommandSlotStatus 判断槽位对应的操作是否已经不在有效执行中，
// 从而允许在容器身份核对通过后回收槽位。
// 除 uncertain 外还必须覆盖 running / succeeded / failed / cancelled：
// 进程重启会把 running 永久留在库里，释放失败则会把终态操作留在库里，
// 这两类槽位若不回收会让命令与内网浏览器长期"繁忙不可用"。
// pending 阶段尚未取得槽位，不在回收范围内。
func ReclaimableCommandSlotStatus(status string) bool {
	for _, candidate := range reclaimableCommandSlotStatuses {
		if status == candidate {
			return true
		}
	}
	return false
}

// ReclaimableCommandSlotStatuses 返回可回收状态集合，供存储层条件查询复用，避免两处漂移。
func ReclaimableCommandSlotStatuses() []string {
	return append([]string(nil), reclaimableCommandSlotStatuses...)
}

var reclaimableCommandSlotStatuses = []string{"running", "uncertain", "succeeded", "failed", "cancelled"}
