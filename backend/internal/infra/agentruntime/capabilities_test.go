package agentruntime

import (
	"context"
	"io"
	"testing"
)

func infoRunner(payload string) *fakeRunner {
	return &fakeRunner{onRun: func(_ context.Context, args []string, _ io.Reader, out io.Writer) error {
		_, err := io.WriteString(out, payload)
		return err
	}}
}

// Docker Engine 29 的 docker info 不再提供 CpuCfsQuota/CpuCfsPeriod，字段缺失不应判定不可用。
func TestCheckCapabilitiesAcceptsNewEngineFields(t *testing.T) {
	d := &Docker{runner: infoRunner(`{"OSType":"linux","MemoryLimit":true,"SwapLimit":true}`)}
	if err := d.checkCapabilities(context.Background()); err != nil {
		t.Fatalf("新引擎字段缺失被误判：%v", err)
	}
}

func TestCheckCapabilitiesRejectsExplicitFalseAndWarnings(t *testing.T) {
	cases := []string{
		`{"OSType":"linux","MemoryLimit":false,"SwapLimit":true}`,
		`{"OSType":"linux","MemoryLimit":true,"SwapLimit":true,"PidsLimit":false}`,
		`{"OSType":"linux","MemoryLimit":true,"SwapLimit":true,"Warnings":["no swap limit support"]}`,
		`{"OSType":"windows","MemoryLimit":true,"SwapLimit":true}`,
	}
	for _, payload := range cases {
		d := &Docker{runner: infoRunner(payload)}
		if err := d.checkCapabilities(context.Background()); err == nil {
			t.Fatalf("应拒绝的 info 未被拒绝：%s", payload)
		}
	}
}
