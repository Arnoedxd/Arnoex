package guard

import "regexp"

var (
	auditURLAuthRE      = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)([^/\s:@]+):([^/\s@]+)@`)
	auditAuthHeaderRE   = regexp.MustCompile(`(?i)(\bAuthorization\s*:\s*)(?:Bearer\s+)?\S+`)
	auditCookieHeaderRE = regexp.MustCompile(`(?i)(\b(?:Cookie|Set-Cookie)\s*:\s*)[^\r\n"']+`)
	auditAPIKeyHeaderRE = regexp.MustCompile(`(?i)(\b(?:X-Api-Key|Api-Key|X-Auth-Token)\s*:\s*)[^\s"']+`)
	auditBearerRE       = regexp.MustCompile(`(?i)(\bBearer\s+)[A-Za-z0-9._~+/\-=]+`)
	auditFlagSecretRE   = regexp.MustCompile(`(?i)(--?(?:password|passwd|pwd|token|api[-_]?key|secret)\s*[=:]?\s*)(?:"[^"]*"|'[^']*'|[^\s"']+)`)
)

// redactAuditCommand removes common credential forms before a shell command is
// stored in the in-memory audit ring / returned by the audit API. It is a
// defense-in-depth aid for logs, not a substitute for avoiding secrets in argv.
func redactAuditCommand(cmd string) string {
	cmd = auditURLAuthRE.ReplaceAllString(cmd, `${1}***:***@`)
	cmd = auditAuthHeaderRE.ReplaceAllString(cmd, `${1}***`)
	cmd = auditCookieHeaderRE.ReplaceAllString(cmd, `${1}***`)
	cmd = auditAPIKeyHeaderRE.ReplaceAllString(cmd, `${1}***`)
	cmd = auditBearerRE.ReplaceAllString(cmd, `${1}***`)
	cmd = auditFlagSecretRE.ReplaceAllString(cmd, `${1}***`)
	return cmd
}
