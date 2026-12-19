package server

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// maxSSEPerIP 是单个客户端 IP 允许并存的 SSE 连接数。
//
// 浏览器对同一域名只给 6 个 HTTP/1.1 并发连接。前端一次挂载会开 2 条 SSE
// （logs/stream、activity/stream）。组件重挂载若没 close，旧连接滞留，
// 累积到 6 条就把连接池占满，普通轮询全部排队 —— 表现为页面「一直挂起」，
// 只有刷新（强制断开全部连接）才恢复。实测确实观察到 6 条跨 90 秒不释放的长连接。
//
// 取 3：正常场景允许 2 条并存，同时永远给普通请求留出名额。
const maxSSEPerIP = 3

type sseConn struct {
	id     uint64
	ip     string
	cancel context.CancelFunc
	opened time.Time
}

type sseRegistry struct {
	mu     sync.Mutex
	nextID uint64
	conns  map[uint64]*sseConn
	active int64
}

var sseReg = &sseRegistry{conns: make(map[uint64]*sseConn)}

func isSSEPath(p string) bool {
	return strings.HasSuffix(p, "/logs/stream") ||
		strings.HasSuffix(p, "/activity/stream") ||
		strings.HasSuffix(p, "/update/stream")
}

func clientIP(r *http.Request) string {
	if v := r.Header.Get("X-Forwarded-For"); v != "" {
		if i := strings.IndexByte(v, ','); i > 0 {
			return strings.TrimSpace(v[:i])
		}
		return strings.TrimSpace(v)
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// register 登记一条 SSE，返回供 handler 使用的可取消 context。
// 同 IP 超过上限时淘汰最老的那条（cancel 它的 context，让对应 handler 退出）。
func (g *sseRegistry) register(ip string, parent context.Context) (uint64, context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)

	g.mu.Lock()
	defer g.mu.Unlock()

	var oldestID uint64
	var oldestTime time.Time
	first := true
	count := 0
	for id, c := range g.conns {
		if c.ip != ip {
			continue
		}
		count++
		if first || c.opened.Before(oldestTime) {
			oldestID, oldestTime, first = id, c.opened, false
		}
	}
	if count >= maxSSEPerIP && oldestID != 0 {
		if victim := g.conns[oldestID]; victim != nil {
			// 直接取消它自己的 context —— 那个 handler 正在 select <-ctx.Done()
			victim.cancel()
			delete(g.conns, oldestID)
			atomic.AddInt64(&g.active, -1)
		}
	}

	g.nextID++
	id := g.nextID
	g.conns[id] = &sseConn{id: id, ip: ip, cancel: cancel, opened: time.Now()}
	atomic.AddInt64(&g.active, 1)
	return id, ctx, cancel
}

func (g *sseRegistry) unregister(id uint64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.conns[id]; ok {
		delete(g.conns, id)
		atomic.AddInt64(&g.active, -1)
	}
}

// SSEGate 限制每条客户端 IP 并存的 SSE 数量。非 SSE 路径原样透传。
func SSEGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isSSEPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		ip := clientIP(r)
		id, ctx, cancel := sseReg.register(ip, r.Context())
		defer func() {
			cancel()
			sseReg.unregister(id)
		}()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// SSESnapshot 返回当前 SSE 注册表内容，供诊断端点使用。
func SSESnapshot() []map[string]any {
	sseReg.mu.Lock()
	defer sseReg.mu.Unlock()
	out := make([]map[string]any, 0, len(sseReg.conns))
	now := time.Now()
	for id, c := range sseReg.conns {
		out = append(out, map[string]any{
			"id":      id,
			"ip":      c.ip,
			"age_sec": int(now.Sub(c.opened).Seconds()),
		})
	}
	return out
}
