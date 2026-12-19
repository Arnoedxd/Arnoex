package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	einotool "github.com/cloudwego/eino/components/tool"
	"github.com/jaykwok/artex/db"
	einotools "github.com/jaykwok/artex/internal/einoruntime/tools"
	"github.com/jaykwok/artex/webshell"
)

// shellTaskTools returns the WebShell workbench tool set bound to one shell-mode
// task. These tools are attached only to shell-mode worker/planner agents; the
// regular pentest agents never see them.
func (s *Server) shellTaskTools(t *Task) []einotool.BaseTool {
	if t == nil || t.Mode != db.TaskModeShell {
		return nil
	}
	taskID, _ := strconv.ParseInt(t.ID, 10, 64)
	return []einotool.BaseTool{
		s.toolShellTemplates(),
		s.toolShellGenerate(taskID),
		s.toolShellList(taskID),
		s.toolShellRegister(taskID),
		s.toolShellDelete(taskID),
		s.toolShellTest(taskID),
		s.toolShellExec(taskID),
		s.toolShellUpload(taskID),
	}
}

func shellTool(name, desc string, schema map[string]any, readOnly bool, run func(context.Context, json.RawMessage) (string, error)) einotool.BaseTool {
	return einotools.NewFuncTool(name, desc, schema, readOnly, readOnly, func(ctx context.Context, raw string) (string, error) {
		return run(ctx, json.RawMessage(raw))
	})
}

func shellIntParam(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func shellToolObject(props map[string]any, required ...string) map[string]any {
	obj := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		obj["required"] = required
	}
	return obj
}

func shellToolProperties(pairs ...any) map[string]any {
	props := map[string]any{}
	for i := 0; i+1 < len(pairs); i += 2 {
		props[pairs[i].(string)] = pairs[i+1]
	}
	return props
}

func decodeShellToolArgs(raw json.RawMessage, out any) error {
	if len(strings.TrimSpace(string(raw))) == 0 {
		raw = json.RawMessage(`{}`)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("invalid args: %w", err)
	}
	return nil
}

func (s *Server) shellRecordForTask(taskID int64, rawID any) (*db.WebShell, error) {
	var idStr string
	switch v := rawID.(type) {
	case string:
		idStr = strings.TrimSpace(v)
	case float64:
		idStr = strconv.FormatInt(int64(v), 10)
	case int64:
		idStr = strconv.FormatInt(v, 10)
	case int:
		idStr = strconv.Itoa(v)
	default:
		return nil, fmt.Errorf("webshell id 无效")
	}
	rec, err := s.webShellByID(idStr)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, fmt.Errorf("webshell #%s 不存在", idStr)
	}
	if rec.TaskID != taskID {
		return nil, fmt.Errorf("webshell #%d 不属于当前任务 (task_id=%d)", rec.ID, rec.TaskID)
	}
	return rec, nil
}

func (s *Server) toolShellTemplates() einotool.BaseTool {
	return shellTool(
		"webshell_templates",
		"列出内置 WebShell 生成预设（PHP/JSP/ASP/ASPX + 对应协议）以及已保存的自定义模板。生成 shell 前先看这里。",
		shellToolObject(map[string]any{}),
		true,
		func(ctx context.Context, raw json.RawMessage) (string, error) {
			payload, err := s.webShellTemplatesPayload()
			if err != nil {
				return toolErr(err.Error())
			}
			return jsonResult(payload)
		},
	)
}

func (s *Server) toolShellGenerate(taskID int64) einotool.BaseTool {
	schema := shellToolObject(shellToolProperties(
		"preset", strParam("内置预设 key（来自 webshell_templates），如 php-eval / antsword-php / php-base64 / php-gzinflate / php-xor / php-behinder / jsp-cmd / asp-cmd / aspx-cmd"),
		"template_id", shellIntParam("已保存的自定义模板 id（可选）"),
		"template", strParam("自定义模板正文，支持 {{password}} / {{key}} 占位符（可选；给定时以模板正文为准）"),
		"password", strParam("shell 参数名/密码（默认 pass；1-64 位 A-Z a-z 0-9 _ . @ -）"),
		"key", strParam("16 字节密钥（xor/behinder 用，默认 e45e329feb5d925b）"),
		"filename", strParam("生成文件名，如 shell.php（默认 <preset>.<ext>）"),
		"language", strParam("php | jsp | asp | aspx"),
		"tool", strParam("chopper | antsword | behinder | godzilla | custom"),
		"protocol", strParam("raw | base64 | gzinflate | xor | behinder | cmd"),
		"param", strParam("请求参数名（默认跟随 password/preset）"),
		"name", strParam("登记记录名（默认文件名）"),
		"register", map[string]any{"type": "boolean", "description": "是否登记为 webshell 记录（默认 true）"},
	))
	return shellTool(
		"webshell_generate",
		"在任务记录中生成一个 WebShell 载荷并（默认）登记为管理记录；返回 record.id、filename、协议/参数与内容预览。载荷压缩+base64 存于记录（不落盘明文，避免本地杀软删除）。用 webshell_upload 上传该记录，再把 URL 填回记录并 webshell_test / webshell_exec 验证 getshell。",
		schema,
		false,
		func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args struct {
				webshell.GenerateRequest
				TemplateID int64  `json:"template_id"`
				Name       string `json:"name"`
				Register   *bool  `json:"register"`
			}
			if err := decodeShellToolArgs(raw, &args); err != nil {
				return toolErr(err.Error())
			}
			register := args.Register == nil || *args.Register
			out, err := s.generateShellRecord(taskID, args.GenerateRequest, args.TemplateID, args.Name, register)
			if err != nil {
				return toolErr(err.Error())
			}
			return jsonResult(out)
		},
	)
}

func (s *Server) toolShellList(taskID int64) einotool.BaseTool {
	return shellTool(
		"webshell_list",
		"列出当前 shell 任务已登记的 WebShell 记录（含 id/url/协议/参数/密钥/状态/本地路径）。",
		shellToolObject(map[string]any{}),
		true,
		func(ctx context.Context, raw json.RawMessage) (string, error) {
			list, err := s.m.pg.ListWebShells(taskID)
			if err != nil {
				return toolErr(err.Error())
			}
			return jsonResult(map[string]any{"webshells": list})
		},
	)
}

func (s *Server) toolShellRegister(taskID int64) einotool.BaseTool {
	schema := shellToolObject(shellToolProperties(
		"name", strParam("记录名（默认用 URL）"),
		"url", strParam("WebShell 的访问 URL（上传成功后填写）"),
		"method", strParam("HTTP 方法，默认 POST"),
		"language", strParam("php | jsp | asp | aspx，默认 php"),
		"tool", strParam("chopper | antsword | behinder | godzilla | custom"),
		"protocol", strParam("raw | base64 | gzinflate | xor | behinder | cmd，默认 raw"),
		"param", strParam("请求参数名，默认 pass"),
		"key", strParam("16 字节密钥（xor/behinder 用）"),
		"exec_template", strParam("命令转代码模板，占位符 {{b64}} {{cmd}} {{js}} {{cmd_asp}}；留空按语言默认"),
		"headers", map[string]any{"type": "object", "description": "附加 HTTP 请求头（字符串键值）"},
		"local_path", strParam("本地 shell 文件路径（可选）"),
		"remote_path", strParam("目标上的路径（可选）"),
		"notes", strParam("备注（可选）"),
	), "url")
	return shellTool(
		"webshell_register",
		"登记一个已上传/已存在的 WebShell 连接（URL + 协议 + 参数 + 密钥），返回含 id 的记录；随后可用 webshell_test / webshell_exec 操作。",
		schema,
		false,
		func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args struct {
				Name         string            `json:"name"`
				URL          string            `json:"url"`
				Method       string            `json:"method"`
				Language     string            `json:"language"`
				Tool         string            `json:"tool"`
				Protocol     string            `json:"protocol"`
				Param        string            `json:"param"`
				Key          string            `json:"key"`
				ExecTemplate string            `json:"exec_template"`
				Headers      map[string]string `json:"headers"`
				LocalPath    string            `json:"local_path"`
				RemotePath   string            `json:"remote_path"`
				Notes        string            `json:"notes"`
			}
			if err := decodeShellToolArgs(raw, &args); err != nil {
				return toolErr(err.Error())
			}
			if strings.TrimSpace(args.URL) == "" {
				return toolErr("url 为必填")
			}
			if strings.TrimSpace(args.LocalPath) != "" {
				abs, err := s.localDataPath(args.LocalPath)
				if err != nil {
					return toolErr(err.Error())
				}
				args.LocalPath = abs
			}
			rec := &db.WebShell{
				TaskID:       taskID,
				Name:         strings.TrimSpace(args.Name),
				URL:          strings.TrimSpace(args.URL),
				Method:       args.Method,
				Language:     args.Language,
				Tool:         args.Tool,
				Protocol:     args.Protocol,
				Param:        args.Param,
				SecretKey:    args.Key,
				ExecTemplate: args.ExecTemplate,
				Headers:      args.Headers,
				LocalPath:    args.LocalPath,
				RemotePath:   args.RemotePath,
				Status:       "registered",
				Notes:        args.Notes,
			}
			if rec.Name == "" {
				rec.Name = rec.URL
			}
			created, err := s.m.pg.CreateWebShell(rec)
			if err != nil {
				return toolErr(err.Error())
			}
			return jsonResult(created)
		},
	)
}

func (s *Server) toolShellDelete(taskID int64) einotool.BaseTool {
	schema := shellToolObject(shellToolProperties("id", shellIntParam("webshell 记录 id")), "id")
	return shellTool(
		"webshell_delete",
		"删除当前任务的某条 WebShell 记录。",
		schema,
		false,
		func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args struct {
				ID any `json:"id"`
			}
			if err := decodeShellToolArgs(raw, &args); err != nil {
				return toolErr(err.Error())
			}
			rec, err := s.shellRecordForTask(taskID, args.ID)
			if err != nil {
				return toolErr(err.Error())
			}
			if err := s.m.pg.DeleteWebShell(rec.ID); err != nil {
				return toolErr(err.Error())
			}
			return jsonResult(map[string]any{"deleted": true, "id": rec.ID})
		},
	)
}

func (s *Server) toolShellTest(taskID int64) einotool.BaseTool {
	schema := shellToolObject(shellToolProperties("id", shellIntParam("webshell 记录 id")), "id")
	return shellTool(
		"webshell_test",
		"向 WebShell 发送 echo webshell_ping_ok 并检查回显，验证连接是否可用；返回 ok/output/record，并更新 connected/dead 状态。",
		schema,
		false,
		func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args struct {
				ID any `json:"id"`
			}
			if err := decodeShellToolArgs(raw, &args); err != nil {
				return toolErr(err.Error())
			}
			rec, err := s.shellRecordForTask(taskID, args.ID)
			if err != nil {
				return toolErr(err.Error())
			}
			return jsonResult(s.testShellRecord(ctx, rec))
		},
	)
}

func (s *Server) toolShellExec(taskID int64) einotool.BaseTool {
	schema := shellToolObject(shellToolProperties(
		"id", shellIntParam("webshell 记录 id"),
		"command", strParam("要在目标上执行的系统命令，如 whoami / id / uname -a"),
	), "id", "command")
	return shellTool(
		"webshell_exec",
		"通过已登记的 WebShell 在目标上执行一条命令并返回 stdout/stderr 回显（按记录的协议/参数/密钥发送）；返回 ok/output/error。",
		schema,
		false,
		func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args struct {
				ID      any    `json:"id"`
				Command string `json:"command"`
			}
			if err := decodeShellToolArgs(raw, &args); err != nil {
				return toolErr(err.Error())
			}
			rec, err := s.shellRecordForTask(taskID, args.ID)
			if err != nil {
				return toolErr(err.Error())
			}
			return jsonResult(s.execShellRecord(ctx, rec, args.Command))
		},
	)
}

func (s *Server) toolShellUpload(taskID int64) einotool.BaseTool {
	schema := shellToolObject(shellToolProperties(
		"id", shellIntParam("webshell 记录 id（webshell_generate 返回的 record.id）"),
		"url", strParam("上传接口 URL（如 http://target/upload.php）"),
		"field", strParam("文件表单字段名，默认 file"),
		"filename", strParam("上传文件名，默认本地文件名"),
		"method", strParam("HTTP 方法，默认 POST multipart"),
		"fields", map[string]any{"type": "object", "description": "附带表单字段（字符串键值）"},
		"headers", map[string]any{"type": "object", "description": "附加请求头（字符串键值）"},
		"local_path", strParam("要上传的本地文件路径（可选；默认上传记录内的 payload，local_path 必须在 ARNOEX data 目录内）"),
		"timeout_seconds", shellIntParam("超时秒数，默认 30"),
	), "id", "url")
	return shellTool(
		"webshell_upload",
		"把该记录内的 WebShell 载荷（或 local_path 指定的 data 目录内文件）multipart 上传到目标 URL（文件字段默认 file），返回 HTTP 状态码/响应体；2xx 时记录状态改为 uploaded。",
		schema,
		false,
		func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args struct {
				ID any `json:"id"`
			}
			_ = json.Unmarshal(raw, &args)
			rec, err := s.shellRecordForTask(taskID, args.ID)
			if err != nil {
				return toolErr(err.Error())
			}
			var req shellUploadAPIRequest
			if err := decodeShellToolArgs(raw, &req); err != nil {
				return toolErr(err.Error())
			}
			if strings.TrimSpace(req.URL) == "" {
				return toolErr("url 为必填（上传接口地址）")
			}
			return jsonResult(s.uploadShellFile(ctx, rec, req))
		},
	)
}
