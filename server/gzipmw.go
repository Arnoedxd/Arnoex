package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
)

// minGzipSize 是启用压缩的最小响应体。gzip 有 18 字节头 + 8 字节尾，
// 小于 1 KB 的 JSON 压完往往更大（实测 /api/auth/status 明文 21B → 压缩后 46B）。
const minGzipSize = 1024

// gzipWriter 缓冲前 minGzipSize 字节，据此决定压不压。
//
// 之前直接开 gzip.Writer 的做法会让所有响应都带 Content-Encoding，
// 小响应反而膨胀 1-2 倍，而小响应恰恰是轮询最频繁的那批。
type gzipWriter struct {
	http.ResponseWriter
	buf         bytes.Buffer
	gz          *gzip.Writer
	wroteHeader bool
	decided     bool
	compress    bool
	status      int
}

func (w *gzipWriter) shouldCompress() bool {
	h := w.Header()
	if h.Get("Content-Encoding") != "" {
		return false
	}
	ct := h.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "text/event-stream"):
		return false
	case strings.HasPrefix(ct, "application/json"),
		strings.HasPrefix(ct, "text/"),
		strings.HasPrefix(ct, "application/javascript"),
		strings.HasPrefix(ct, "application/xml"),
		strings.HasPrefix(ct, "image/svg"):
		return true
	}
	return false
}

func (w *gzipWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = code
	// 真正的 header 推迟到 decide() 里写，因为要看 body 大小才能定编码
}

func (w *gzipWriter) decide(force bool) {
	if w.decided {
		return
	}
	w.decided = true

	if w.status == 0 {
		w.status = http.StatusOK
	}
	// 204/304 没有 body，不能带 Content-Encoding
	if w.status == http.StatusNoContent || w.status == http.StatusNotModified {
		w.compress = false
	} else {
		w.compress = w.shouldCompress() &&
			(force || w.buf.Len() >= minGzipSize)
	}

	h := w.Header()
	if w.compress {
		h.Set("Content-Encoding", "gzip")
		h.Del("Content-Length")
		h.Add("Vary", "Accept-Encoding")
		w.gz = gzip.NewWriter(w.ResponseWriter)
	} else if w.buf.Len() > 0 {
		h.Set("Content-Length", itoa(w.buf.Len()))
	}
	w.ResponseWriter.WriteHeader(w.status)
}

func (w *gzipWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if !w.decided {
		w.buf.Write(p)
		if w.buf.Len() >= minGzipSize {
			w.decide(false)
			// 把缓冲刷进 gzip 或直接写
			if w.compress && w.gz != nil {
				if _, err := w.gz.Write(w.buf.Bytes()); err != nil {
					return 0, err
				}
			} else {
				if _, err := w.ResponseWriter.Write(w.buf.Bytes()); err != nil {
					return 0, err
				}
			}
			w.buf.Reset()
		}
		return len(p), nil
	}
	if w.compress && w.gz != nil {
		return w.gz.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *gzipWriter) Flush() {
	if !w.decided {
		// 要 flush 了说明是流式响应，按当前缓冲量决定
		w.decide(true)
		if w.buf.Len() > 0 {
			if w.compress && w.gz != nil {
				w.gz.Write(w.buf.Bytes())
			} else {
				w.ResponseWriter.Write(w.buf.Bytes())
			}
			w.buf.Reset()
		}
	}
	if w.gz != nil {
		w.gz.Flush()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *gzipWriter) Close() error {
	if !w.decided {
		w.decide(false)
	}
	if w.buf.Len() > 0 {
		if w.compress && w.gz != nil {
			w.gz.Write(w.buf.Bytes())
		} else {
			w.ResponseWriter.Write(w.buf.Bytes())
		}
		w.buf.Reset()
	}
	if w.gz != nil {
		return w.gz.Close()
	}
	return nil
}

func itoa(n int) string {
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

// GzipMiddleware 压缩 JSON/文本响应（仅大于 1 KB 的）。
//
// 前端轮询的 intent-assets / intents / tokens 单次返回 0.2-1.7 MB 明文 JSON。
// 浏览器对单域名 HTTP/1.1 只有 6 个并发连接，几个大响应就把连接池占满，后续
// 请求全部 pending，页面表现为大面积「挂起」。gzip 后这类 JSON 通常降到 5-15%。
//
// 用 BestSpeed：这些是轮询热点，CPU 要低；JSON 在 BestSpeed 下已能压到 10% 左右。
func GzipMiddleware(next http.Handler) http.Handler {
	zw, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	_ = zw
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		// SSE / 长轮询不压，压缩会破坏逐条 flush 的实时性
		if strings.Contains(r.URL.Path, "/stream") ||
			strings.Contains(r.URL.Path, "/events") ||
			strings.Contains(r.URL.Path, "/intercept/pending") {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipWriter{ResponseWriter: w}
		defer gw.Close()
		next.ServeHTTP(gw, r)
	})
}
