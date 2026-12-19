package server

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"strings"
)

// etagPaths 是需要 ETag 的重轮询接口。
//
// 任务详情页每 5 秒轮询这些接口，单次响应 0.2-1.7 MB，而数据往往几分钟才变一次。
// 没有 ETag 时每次都全量重传，把 HTTP/1.1 的 6 个并发连接占满（其中 2 个还被
// SSE 长连接常驻），页面停留久了新请求就排队，表现为大面积「未加载」。
var etagPaths = []string{
	"/intent-assets",
	"/intents",
	"/tokens",
	"/stats",
	"/coverage",
	"/asset-refs",
	"/scope",
	"/goals",
	"/constraints",
	"/exploration/findings",
	"/exploration/activity",
	"/intercept/pending",
	"/intercept/history",
}

func wantsETag(p string) bool {
	if !strings.HasPrefix(p, "/api/") {
		return false
	}
	for _, suf := range etagPaths {
		if strings.Contains(p, suf) {
			return true
		}
	}
	return false
}

// bufferedBody 把响应暂存起来，据此算 ETag 并决定是否返回 304。
type bufferedBody struct {
	http.ResponseWriter
	buf         bytes.Buffer
	status      int
	wroteHeader bool
	tooBig      bool
}

const maxETagBody = 8 << 20 // 8 MB，超过就不做 ETag，直接流式写

func (b *bufferedBody) WriteHeader(code int) {
	if b.wroteHeader {
		return
	}
	b.wroteHeader = true
	b.status = code
}

func (b *bufferedBody) Write(p []byte) (int, error) {
	if !b.wroteHeader {
		b.WriteHeader(http.StatusOK)
	}
	if b.tooBig {
		return b.ResponseWriter.Write(p)
	}
	b.buf.Write(p)
	if b.buf.Len() > maxETagBody {
		// 太大，放弃 ETag，把已缓冲的直接写出去
		b.tooBig = true
		b.ResponseWriter.WriteHeader(b.status)
		if _, err := b.ResponseWriter.Write(b.buf.Bytes()); err != nil {
			return 0, err
		}
		b.buf.Reset()
	}
	return len(p), nil
}

func (b *bufferedBody) Flush() {
	if f, ok := b.ResponseWriter.(http.Flusher); ok {
		// 缓冲模式下先吐出去再 flush，保证 SSE 之类不被卡住
		if b.buf.Len() > 0 && !b.tooBig {
			if !b.wroteHeader {
				b.WriteHeader(http.StatusOK)
			}
			b.ResponseWriter.WriteHeader(b.status)
			b.ResponseWriter.Write(b.buf.Bytes())
			b.buf.Reset()
			b.tooBig = true
		}
		f.Flush()
	}
}

// ETagMiddleware 给只读重接口加条件请求支持。
//
// 流程：先缓冲响应体 → 算 md5 作为 ETag → 与 If-None-Match 比对 →
// 命中就回 304（空 body），否则正常回 200 并带上 ETag。
//
// 304 响应让浏览器复用本地缓存，连接立即释放，避免轮询把连接池占满。
func ETagMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !wantsETag(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		bb := &bufferedBody{ResponseWriter: w}
		next.ServeHTTP(bb, r)

		// 已经被放弃缓冲（超限或 Flush 过），直接结束
		if bb.tooBig {
			return
		}
		if !bb.wroteHeader {
			bb.status = http.StatusOK
		}
		// 只对 200 做 ETag；错误响应不缓存
		if bb.status != http.StatusOK {
			w.WriteHeader(bb.status)
			w.Write(bb.buf.Bytes())
			return
		}

		sum := md5.Sum(bb.buf.Bytes())
		tag := `"` + hex.EncodeToString(sum[:]) + `"`

		h := w.Header()
		h.Set("ETag", tag)
		h.Set("Cache-Control", "no-cache")

		if match := r.Header.Get("If-None-Match"); match != "" {
			for _, cand := range strings.Split(match, ",") {
				if strings.TrimSpace(cand) == tag {
					w.WriteHeader(http.StatusNotModified)
					return
				}
			}
		}

		h.Set("Content-Length", itoaETag(bb.buf.Len()))
		w.WriteHeader(bb.status)
		w.Write(bb.buf.Bytes())
	})
}

func itoaETag(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
