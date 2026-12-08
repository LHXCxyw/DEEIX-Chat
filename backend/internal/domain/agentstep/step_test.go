package agentstep

import "testing"

func TestStepValidate(t *testing.T) {
	base := Step{OwnerUserID: 1, ConversationID: 2, RunID: "run-1", Kind: KindCommandExport}
	if err := base.Validate(); err != nil {
		t.Fatalf("合法步骤被拒绝：%v", err)
	}
	broken := base
	broken.Kind = "unknown"
	if err := broken.Validate(); err == nil {
		t.Fatal("未知步骤类型未被拒绝")
	}
	broken = base
	broken.RunID = ""
	if err := broken.Validate(); err == nil {
		t.Fatal("缺少运行标识未被拒绝")
	}
	broken = base
	broken.ConversationID = 0
	if err := broken.Validate(); err == nil {
		t.Fatal("缺少会话标识未被拒绝")
	}
}
