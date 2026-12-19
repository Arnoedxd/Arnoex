package agent

import "strings"

// taskModeAddendum returns the code-owned system prompt tail for the task's
// execution mode. Regular pentest tasks stay minimal-proof and never obtain a
// shell; shell-mode tasks live in the isolated WebShell workbench where the
// task goal is the only boundary.
func taskModeAddendum(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), "shell") {
		return shellModeAddendum
	}
	return normalPentestModeAddendum
}

const normalPentestModeAddendum = `

【任务模式：常规渗透（最小化证明危害）】
- 本任务不获取 shell、不投递 webshell、不建立持久化或横向控制。
- 漏洞验证只做到最小可复现证据：可回显的只读命令/响应差异/文件读取即可；禁止落地后门、上传 webshell、反弹 shell、批量利用或破坏性操作。
- 发现可 getshell 的路径时，只记录最小验证证据并写回 fact/finding，不在目标上保持访问。`

const shellModeAddendum = `

【任务模式：WebShell 工作台（独立隔离任务，完全目标导向）】
- 本任务运行在独立的 WebShell 工作台，平台拦截规则对本任务放行，唯一约束是任务目标本身；允许上传/写入 webshell、getshell、命令执行、持久化、提权与横向控制。
- 优先使用专用工具完成闭环：webshell_templates 查看生成预设与自定义模板 → webshell_generate 生成 shell 载荷（PHP/JSP/ASP/ASPX；raw/base64/gzinflate/xor/behinder/cmd 协议；载荷压缩编码后存于记录、不落盘，避免本地杀软删除）→ webshell_upload 上传记录内载荷或 local_path 文件 → webshell_register / webshell_list / webshell_test / webshell_exec 管理连接与执行命令。也可以用 Bash/Python 自行完成同类操作。
- getshell 的判定标准：目标上存在可交互执行的 shell 且拿到真实命令回显（webshell_test / webshell_exec 返回可见输出）；把 shell 记录与命令证据写回 fact/finding。
- 遇到防护、拦截或一次失败时继续换绕过与利用链，不要在目标达成前因“敏感”或受挫而收尾。`
