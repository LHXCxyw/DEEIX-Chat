package repository

import (
	"context"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/agentstep"
)

// AgentStepRepository 持久化已确认的执行步骤，供中断后人工续跑参考。
type AgentStepRepository interface {
	// Create 在运行内分配下一个序号并写入步骤。
	Create(ctx context.Context, step agentstep.Step) error
	// LatestRunSteps 返回该会话最近一次运行 ID 及其全部步骤。
	LatestRunSteps(ctx context.Context, ownerUserID uint, conversationID uint) (string, []agentstep.Step, error)
}
