// Package webshell implements the template generator and HTTP protocol
// adapters used by the ARTEX web-shell (remote administration shell) workbench.
//
// Generation renders a small server-side shell file from a preset (PHP, JSP,
// ASP, ASPX) or from a caller-supplied template. The protocol client then
// talks to a shell over HTTP using one of several request encodings (raw form
// fields, base64, raw-deflate, XOR, AES-128-CBC body).
package webshell

// Supported shell languages.
const (
	LangPHP  = "php"
	LangJSP  = "jsp"
	LangASP  = "asp"
	LangASPX = "aspx"
)

// Supported request/response encodings.
const (
	ProtoRaw       = "raw"
	ProtoBase64    = "base64"
	ProtoGzinflate = "gzinflate"
	ProtoXOR       = "xor"
	ProtoBehinder  = "behinder"
	ProtoCmd       = "cmd"
)

// DefaultKey is the 16-byte key used by the Behinder v3 default PHP shell: it is
// the first 16 hex chars of md5("rebeyond"). Also used as the ARTEX default key
// for the simplified XOR shell. Helpers never derive it from user input silently;
// callers generating Behinder shells for another password should use
// KeyFromPassword(password).
const DefaultKey = "e45e329feb5d925b"

// Preset describes one built-in generator configuration.
type Preset struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Language    string `json:"language"`
	Tool        string `json:"tool"` // chopper | antsword | behinder | godzilla | custom
	Variant     string `json:"variant"`
	Protocol    string `json:"protocol"`
	Param       string `json:"param"`
	Ext         string `json:"ext"`
	Description string `json:"description"`
	NeedsKey    bool   `json:"needs_key"`
}

// GenerateRequest asks for one shell file to be rendered. When Template is
// non-empty it overrides the preset body and is rendered as a custom template
// ({{password}}, {{key}} / {{key16}} placeholders).
type GenerateRequest struct {
	Preset   string `json:"preset"`
	Password string `json:"password"`
	Key      string `json:"key"`
	Filename string `json:"filename"`
	Template string `json:"template"`
	Language string `json:"language,omitempty"`
	Tool     string `json:"tool,omitempty"`
	Protocol string `json:"protocol,omitempty"`
	Param    string `json:"param,omitempty"`
}

// Generated is the result of rendering a shell file.
type Generated struct {
	Filename string `json:"filename"`
	Language string `json:"language"`
	Tool     string `json:"tool"`
	Preset   string `json:"preset"`
	Protocol string `json:"protocol"`
	Param    string `json:"param"`
	Content  []byte `json:"-"`
	Notes    string `json:"notes"`
}

// RequestSpec describes how to reach one shell endpoint.
type RequestSpec struct {
	URL            string
	Method         string // default POST; GET moves the encoded form data into the query string
	Protocol       string // raw | base64 | gzinflate | xor | behinder | cmd
	Param          string // default "pass"
	Key            string // 16-byte key for xor/behinder
	Headers        map[string]string
	ExecTemplate   string // optional template with {{b64}}, {{cmd}}, {{js}}, {{cmd_asp}}
	TimeoutSeconds int
	Insecure       bool
}

// UploadRequest describes a multipart upload to a target endpoint.
type UploadRequest struct {
	URL            string
	Method         string // default POST
	Field          string // multipart file field, default "file"
	Filename       string
	Content        []byte
	Fields         map[string]string
	Headers        map[string]string
	TimeoutSeconds int
	Insecure       bool
}

// UploadResult is the raw HTTP outcome of an upload attempt. Non-2xx statuses
// are returned as data, not as errors.
type UploadResult struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
}
