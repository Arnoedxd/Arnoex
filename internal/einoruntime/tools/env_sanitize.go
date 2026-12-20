package tools

import "strings"

// SanitizeInheritedEnv removes platform/model/cloud credentials from the
// process environment inherited by task tools. Explicit per-run overrides
// (cfg.BashEnv, sessionEnv) are merged AFTER this function and remain intact,
// so a task that genuinely needs a target credential can still receive it.
func SanitizeInheritedEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		key, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if isSensitiveInheritedEnvKey(key) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func isSensitiveInheritedEnvKey(key string) bool {
	u := strings.ToUpper(strings.TrimSpace(key))
	if strings.HasPrefix(u, "DSH_") || strings.HasPrefix(u, "ARNOEX_") {
		return true
	}
	switch u {
	case "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_ACCESS_KEY_ID",
		"AZURE_CLIENT_SECRET", "GOOGLE_APPLICATION_CREDENTIALS",
		"GH_TOKEN", "GITHUB_TOKEN", "NPM_TOKEN", "HF_TOKEN",
		"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "DEEPSEEK_API_KEY",
		"GEMINI_API_KEY", "GOOGLE_API_KEY", "XAI_API_KEY", "MISTRAL_API_KEY",
		"GROQ_API_KEY", "DASHSCOPE_API_KEY", "MOONSHOT_API_KEY",
		"ZHIPUAI_API_KEY", "OPENROUTER_API_KEY", "SILICONFLOW_API_KEY",
		"TOGETHER_API_KEY", "PERPLEXITY_API_KEY", "FIREWORKS_API_KEY":
		return true
	}
	return strings.HasSuffix(u, "_API_KEY") ||
		strings.HasSuffix(u, "_SECRET") ||
		strings.HasSuffix(u, "_SECRET_KEY") ||
		strings.HasSuffix(u, "_TOKEN") ||
		strings.HasSuffix(u, "_PASSWORD") ||
		strings.HasSuffix(u, "_PASSWD")
}
