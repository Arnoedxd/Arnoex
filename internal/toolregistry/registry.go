// Package toolregistry is the single source of truth for standard external
// attack tools shared by server mounting, capability seeding, prompts and
// tests.
package toolregistry

type ToolSpec struct {
	Name           string `json:"name"`
	Domain         string `json:"domain"`
	RequiredMode   string `json:"required_mode"`
	Description    string `json:"description"`
	Category       string `json:"category"`
	RiskLevel      string `json:"risk_level"`
	DefaultEnabled bool   `json:"default_enabled"`
}

var StandardAttackTools = []ToolSpec{
	{Name: "waf_probe", Domain: "external", RequiredMode: "pentest", Description: "bounded WAF request-variant differential probe", Category: "waf-bypass", RiskLevel: "medium", DefaultEnabled: true},
	{Name: "ssrf_probe", Domain: "external", RequiredMode: "pentest", Description: "bounded SSRF target differential probe", Category: "ssrf", RiskLevel: "high", DefaultEnabled: true},
	{Name: "http_login_check", Domain: "external", RequiredMode: "pentest", Description: "bounded login credential check with lockout stop", Category: "auth", RiskLevel: "medium", DefaultEnabled: true},
	{Name: "sqli_probe", Domain: "external", RequiredMode: "pentest", Description: "bounded SQL error/boolean differential probe", Category: "injection", RiskLevel: "high", DefaultEnabled: true},
	{Name: "jwt_probe", Domain: "external", RequiredMode: "pentest", Description: "bounded JWT variant differential probe", Category: "auth", RiskLevel: "high", DefaultEnabled: true},
	{Name: "graphql_probe", Domain: "external", RequiredMode: "pentest", Description: "read-only GraphQL introspection probe", Category: "api", RiskLevel: "medium", DefaultEnabled: true},
	{Name: "cors_probe", Domain: "external", RequiredMode: "pentest", Description: "bounded CORS configuration probe", Category: "cors", RiskLevel: "medium", DefaultEnabled: true},
	{Name: "open_redirect_probe", Domain: "external", RequiredMode: "pentest", Description: "bounded open redirect parameter probe", Category: "redirect", RiskLevel: "medium", DefaultEnabled: true},
	{Name: "oauth_probe", Domain: "external", RequiredMode: "pentest", Description: "bounded OAuth authorize redirect_uri probe", Category: "oauth", RiskLevel: "high", DefaultEnabled: true},
}

func Names() []string {
	out := make([]string, 0, len(StandardAttackTools))
	for _, spec := range StandardAttackTools {
		out = append(out, spec.Name)
	}
	return out
}
