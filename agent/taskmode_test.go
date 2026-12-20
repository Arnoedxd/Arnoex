package agent

import (
	"strings"
	"testing"

	"github.com/Arnoedxd/Arnoex/internal/toolregistry"
)

func TestTaskModeAddendumSeparatesExternalAndIntranetCapabilities(t *testing.T) {
	standard := taskModeAddendum("pentest")
	if !strings.Contains(standard, "常规任务") || !strings.Contains(standard, "不包含内网内容") {
		t.Fatalf("standard addendum missing boundary: %s", standard)
	}
	if strings.Contains(standard, "允许上传/写入 webshell") || strings.Contains(standard, "优先使用专用工具完成闭环：webshell_templates") {
		t.Fatalf("standard addendum leaked intranet shell instructions: %s", standard)
	}
	if !strings.Contains(standard, "waf_probe") || !strings.Contains(standard, "外部攻击面") {
		t.Fatalf("standard addendum missing attack enhancement: %s", standard)
	}
	if !strings.Contains(standard, "risk_summary") || !strings.Contains(standard, "manual_review_required") {
		t.Fatalf("standard addendum missing risk_summary guidance: %s", standard)
	}
	if !strings.Contains(standard, "ToolResolve") || !strings.Contains(standard, "disabled") {
		t.Fatalf("standard addendum missing runtime tool availability caveat: %s", standard)
	}
	for _, name := range toolregistry.Names() {
		if !strings.Contains(standard, name) {
			t.Fatalf("standard addendum missing registered standard tool %q", name)
		}
	}
	lab := taskModeAddendum("unrestricted")
	if !strings.Contains(lab, "允许内网/后渗透内容") || !strings.Contains(lab, "webshell_templates") {
		t.Fatalf("unrestricted addendum missing intranet capabilities: %s", lab)
	}
	if taskModeAddendum("unrestricted") != taskModeAddendum("shell") {
		t.Fatal("unrestricted and shell aliases must produce the same addendum")
	}
}
