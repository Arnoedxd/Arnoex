package server

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// cacheTTL 是重接口响应的缓存时长。
//
// 前端详情页每 5 秒轮询一批接口，其中 intent-assets 单次 1.7MB、服务端耗时
// 1.18 秒（6881 行 JSON 序列化 + gzip）。取 4 秒：略小于轮询间隔，数据不会
// 明显过期，又让绝大多数请求直接命中内存。
const cacheTTL = 4 * time.Second

// cacheMaxEntries 限制缓存条目数。
const cacheMaxEntries = 64

// cacheMaxTotal 限制缓存占用的总字节数。
//
// 实测单条最大是 intents 的 260KB（压缩后），但前端用不同 before= 翻页时
// 键会变多，需要总预算兜底，防止极端情况把进程内存撑爆。
const cacheMaxTotal = 32 << 20 // 32 MB

type cacheEntry struct {
	status  int
	header  http.Header
	body    []byte
	stored  time.Time
}

type respCache struct {
	mu      sync.RWMutex
	entries map[string]*cacheEntry
	total   int // 已占用字节数
}

var heavyCache = &respCache{entries: make(map[string]*cacheEntry)}

// cachePaths 是需要短缓存的路径片段。只包含轮询热点且只读的接口。
var cachePaths = []string{
	"/intent-assets",
	"/intents",
	// /exploration/tokens 单次 4.4 秒、/stats 单次 1.8 秒，是拖垮连接池的主因。
	// 这两个之前漏在名单外，每 5 秒轮询都要吃满连接。
	"/tokens",
	"/stats",
	"/coverage",
	"/asset-refs",
	"/goals",
	"/constraints",
	"/exploration/findings",
	"/exploration/activity",
	"/intercept/pending",
	"/intercept/task",
	"/intercept/history",
}

func cacheable(p string) bool {
	if !strings.HasPrefix(p, "/api/") {
		return false
	}
	for _, suf := range cachePaths {
		if strings.Contains(p, suf) {
			return true
		}
	}
	return false
}

func (c *respCache) get(key string) *cacheEntry {
	c.mu.RLock()
	e := c.entries[key]
	c.mu.RUnlock()
	if e == nil {
		return nil
	}
	if time.Since(e.stored) > cacheTTL {
		c.mu.Lock()
		delete(c.entries, key)
		c.mu.Unlock()
		return nil
	}
	return e
}

func (c *respCache) put(key string, e *cacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// 先扣掉同键旧值占用的字节
	if old := c.entries[key]; old != nil {
		c.total -= len(old.body)
	}

	// 条目数超限或总字节超预算时，按写入时间淘汰最旧的
	for (len(c.entries) >= cacheMaxEntries || c.total+len(e.body) > cacheMaxTotal) && len(c.entries) > 0 {
		var oldestKey string
		var oldest time.Time
		first := true
		for k, v := range c.entries {
			if first || v.stored.Before(oldest) {
				oldestKey, oldest, first = k, v.stored, false
			}
		}
		if oldestKey == "" {
			break
		}
		c.total -= len(c.entries[oldestKey].body)
		delete(c.entries, oldestKey)
	}

	// 单条就超预算，放弃缓存
	if len(e.body) > cacheMaxTotal {
		return
	}

	c.entries[key] = e
	c.total += len(e.body)
}

// recorder 捕获 handler 输出的完整响应（状态行 + 头 + body）。
type recorder struct {
	http.ResponseWriter
	buf         []byte
	status      int
	wroteHeader bool
	tooBig      bool
}

const cacheMaxBody = 2 << 20 // 2MB 上限，超过这条就不缓存（实测最大 260KB）

func (r *recorder) WriteHeader(code int) {
	if r.wroteHeader {
		return
	}
	r.wroteHeader = true
	r.status = code
}

func (r *recorder) Write(p []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	if r.tooBig {
		return r.ResponseWriter.Write(p)
	}
	r.buf = append(r.buf, p...)
	if len(r.buf) > cacheMaxBody {
		r.tooBig = true
		// 放弃缓存，把已缓冲的吐出去
		r.ResponseWriter.WriteHeader(r.status)
		if _, err := r.ResponseWriter.Write(r.buf); err != nil {
			return 0, err
		}
		r.buf = r.buf[:0]
	}
	return len(p), nil
}

func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		if !r.tooBig && !r.wroteHeader {
			r.WriteHeader(http.StatusOK)
		}
		if len(r.buf) > 0 && !r.tooBig {
			r.ResponseWriter.WriteHeader(r.status)
			r.ResponseWriter.Write(r.buf)
			r.buf = r.buf[:0]
			r.tooBig = true
		}
		f.Flush()
	}
}

// ResponseCacheMiddleware 缓存重接口的最终响应字节。
//
// 命中后不再查库、不再序列化、不再压缩，直接把内存里的字节写回，
// 顺带按 ETag 判断能否返回 304。这样前端轮询的连接占用从 1.18 秒降到微秒级，
// 不会再出现「停留久了请求排不上队」。
func ResponseCacheMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !cacheable(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		// 按 path+query+是否接受 gzip 区分缓存键
		acceptGzip := strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
		key := r.URL.Path
		if r.URL.RawQuery != "" {
			key += "?" + r.URL.RawQuery
		}
		if acceptGzip {
			key += "|gz"
		}

		if e := heavyCache.get(key); e != nil {
			// 命中：先看能不能直接 304
			if inm := r.Header.Get("If-None-Match"); inm != "" && e.header != nil {
				tag := e.header.Get("ETag")
				if tag != "" {
					for _, cand := range strings.Split(inm, ",") {
						if strings.TrimSpace(cand) == tag {
							w.Header().Set("ETag", tag)
							w.WriteHeader(http.StatusNotModified)
							return
						}
					}
				}
			}
			for k, vals := range e.header {
				for _, v := range vals {
					w.Header().Add(k, v)
				}
			}
			w.WriteHeader(e.status)
			if len(e.body) > 0 {
				w.Write(e.body)
			}
			return
		}

		// 未命中：正常执行并录制
		rec := &recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)

		if rec.tooBig {
			return // 已经流式写出去了
		}
		if !rec.wroteHeader {
			rec.status = http.StatusOK
		}

		hdr := w.Header().Clone()
		// 缓存 200 和 304 之外的都别存（错误响应可能瞬变）
		if rec.status == http.StatusOK {
			body := make([]byte, len(rec.buf))
			copy(body, rec.buf)
			heavyCache.put(key, &cacheEntry{
				status: rec.status,
				header: hdr,
				body:   body,
				stored: time.Now(),
			})
		}

		w.WriteHeader(rec.status)
		if len(rec.buf) > 0 {
			w.Write(rec.buf)
		}
	})
}
