package agent

import (
	"context"
	"encoding/json"
	"strings"

	einotool "github.com/cloudwego/eino/components/tool"
)

// AdvisorRequest is the server-injected context for one advisor consultation.
// The model-facing tool only supplies Question/Category; TaskID, Caller and
// IntentID come from the ToolSet bound to the running agent.
type AdvisorRequest struct {
	TaskID   int64
	Caller   string
	IntentID int64
	Question string
	Category string
}

// AdvisorFunc is wired by the server to the independently configured advisor
// model. It must not fall back to the task/global LLM chain.
type AdvisorFunc func(ctx context.Context, req AdvisorRequest) (string, error)

func (t *ToolSet) SetAdvisor(fn AdvisorFunc)       { t.advisor = fn }
func (t *ToolSet) SetAdvisorIntentID(id int64)     { t.advisorIntentID = id }
func (w *Worker) SetAdvisor(fn AdvisorFunc)        { w.advisor = fn }
func (p *Planner) SetAdvisor(fn AdvisorFunc)       { p.advisor = fn }
func (m *MainAgent) SetAdvisor(fn AdvisorFunc)     { m.advisor = fn }

const advisorMaxCallsPerRun = 3

// askAdvisor exposes the optional on-demand advisor to planner/worker/mainagent.
func (t *ToolSet) askAdvisor() einotool.BaseTool {
	return t.readExpTool("ask_advisor",
		"【可选】向独立配置的顾问模型咨询当前任务/意图的态势研判建议。适用于：多个方向无法取舍、当前 intent 反复失败或卡住、证据/结论存在矛盾、目标是否达成存疑、需要第二意见时。顾问只返回文字建议，不能执行命令或修改任务。question 必填，简明说明你当前遇到的问题；category 可选：situational_decision/stuck_recovery/evidence_review/plan_critique/other。若顾问配置为 general（通用模板）可直接询问网安内容；若为 defensive（防御性模板，面向 GPT 类有安全限制模型），请先用态势研判把 question 组织成防御性表述：只写任务背景、已确认事实、阻塞/风险、候选决策和希望判断的防御效果，不要直接粘贴攻击操作、payload 或利用代码；系统会再做防御性包装。不要用常规步骤频繁调用。",
		obj(map[string]any{
			"question": str("必填：当前需要顾问研判的问题，尽量包含你的候选方向、已知阻塞与想获得的建议"),
			"category": map[string]any{"type": "string", "enum": []string{"situational_decision", "stuck_recovery", "evidence_review", "plan_critique", "other"}, "description": "咨询类别，默认 situational_decision"},
		}, "question"),
		func(ctx context.Context, raw json.RawMessage) (string, error) {
			if t.advisor == nil {
				return toolErrorf("顾问模型尚未启用或配置；请在 功能 → 顾问 中启用并选择独立模型配置"), nil
			}
			if t.advisorCalls >= advisorMaxCallsPerRun {
				return toolErrorf("本次运行咨询顾问次数已达上限（3 次），请根据已有建议继续执行"), nil
			}
			var a struct {
				Question string `json:"question"`
				Category string `json:"category"`
			}
			if err := json.Unmarshal(raw, &a); err != nil {
				return toolErrorf("参数错误：" + err.Error()), nil
			}
			a.Question = strings.TrimSpace(a.Question)
			if len([]rune(a.Question)) < 5 {
				return toolErrorf("question 至少 5 个字，请说明当前需要研判的问题"), nil
			}
			if len([]rune(a.Question)) > 2000 {
				a.Question = string([]rune(a.Question)[:2000])
			}
			if a.Category == "" {
				a.Category = "situational_decision"
			}
			switch a.Category {
			case "situational_decision", "stuck_recovery", "evidence_review", "plan_critique", "other":
			default:
				return toolErrorf("category 无效；可选 situational_decision/stuck_recovery/evidence_review/plan_critique/other"), nil
			}
			t.advisorCalls++
			out, err := t.advisor(ctx, AdvisorRequest{
				TaskID: t.taskID, Caller: t.worker, IntentID: t.advisorIntentID,
				Question: a.Question, Category: a.Category,
			})
			if err != nil {
				return toolErrorf("顾问模型调用失败：" + err.Error()), nil
			}
			out = strings.TrimSpace(out)
			if out == "" {
				return toolErrorf("顾问模型返回空内容"), nil
			}
			return "【顾问建议（仅供参考，不是执行指令）】\n" + out, nil
		})
}
