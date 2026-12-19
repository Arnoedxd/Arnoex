// Package egress 是"平台自己发往目标的 HTTP 请求"的节流器。
//
// 移植自 BaaRai/ARTEX 的 egress 包，按本机情况做了裁剪：
//   - 去掉 per-task 的响应合并/缓存（那部分依赖 intercept 的目标作用域上下文，
//     本地没有等价物；缓存也容易让渗透测试拿到过期响应，宁可少一层优化）；
//   - 保留真正防封禁的那几件：每主机令牌桶、抖动、每主机与全局并发上限、
//     429/503 的 Retry-After 退避重试、可选的统一 User-Agent；
//   - 默认 profile 是 off，**严格直通**：不改变任何请求与耗时。
//
// 为什么需要它：本地既有 MITM 录制代理（8788）、又有自定义 http 工具、还有
// enrich 的指纹探测，三处都会向目标发包。没有统一节流时，一个任务里几条线
// 同时打同一个站，很容易触发 WAF/风控，直接后果是"目标 403、后续所有测试都
// 拿不到真实响应"。这是把"能不能测下去"这件事变成配置，而不是靠运气。
package egress

import (
	"context"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// Profile 是一个噪声档位。零值 Profile 等于 off。
type Profile struct {
	Name       string
	RPS        float64       // 每主机每秒补充的令牌数；0 = 关闭
	Burst      int           // 每主机桶容量
	MaxPerHost int           // 每主机并发请求上限
	MaxGlobal  int           // 全局并发请求上限
	Jitter     float64       // 每次发送前随机等待 [0, min(Jitter/RPS, MaxJitter)]
	MaxRetries int           // 429/503 后最多重试几次（仅无 body 的 GET/HEAD/OPTIONS）
	BaseDelay  time.Duration // 没有 Retry-After 时的退避基数，每次翻倍
	MaxDelay   time.Duration // 单次退避上限；Retry-After 超过它则不重试
	UserAgent  string        // 请求没有 UA 时补上；空 = 不改
}

// MaxJitter 是单次抖动的上限。
const MaxJitter = 250 * time.Millisecond

// Profiles 是 ARTEX_NOISE_PROFILE 除 off（默认）之外可选的值。
var Profiles = map[string]Profile{
	"quiet":      {Name: "quiet", RPS: 2, Burst: 4, MaxPerHost: 1, MaxGlobal: 8, Jitter: 0.5, MaxRetries: 3, BaseDelay: 2 * time.Second, MaxDelay: time.Minute},
	"balanced":   {Name: "balanced", RPS: 5, Burst: 10, MaxPerHost: 2, MaxGlobal: 16, Jitter: 0.2, MaxRetries: 3, BaseDelay: time.Second, MaxDelay: 30 * time.Second},
	"aggressive": {Name: "aggressive", RPS: 20, Burst: 40, MaxPerHost: 4, MaxGlobal: 32, Jitter: 0.1, MaxRetries: 2, BaseDelay: 500 * time.Millisecond, MaxDelay: 10 * time.Second},
}

// ProfileByName 按名字取档位（off/quiet/balanced/aggressive，大小写不敏感）。
// ok=false 表示名字不认识。非 off 的档位会带上 ARTEX_TARGET_USER_AGENT。
func ProfileByName(name string) (p Profile, ok bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "off" {
		return Profile{Name: "off"}, true
	}
	if p, ok = Profiles[name]; !ok {
		return Profile{Name: "off"}, false
	}
	if ua := strings.TrimSpace(os.Getenv("ARTEX_TARGET_USER_AGENT")); ua != "" {
		if strings.ContainsFunc(ua, unicode.IsControl) {
			// 含控制字符的 UA 会被 net/http 拒绝发送，直接忽略而不是让请求失败。
			ua = ""
		}
		p.UserAgent = ua
	}
	return p, true
}

// ProfileFromEnv 取 ARTEX_NOISE_PROFILE 指定的档位；未设置/off/未知都是 off。
func ProfileFromEnv() Profile {
	name := strings.TrimSpace(os.Getenv("ARTEX_NOISE_PROFILE"))
	p, ok := ProfileByName(name)
	if !ok && name != "" {
		// 未知档位按 off 处理，但要让运维在日志里看到自己写错了。
		return Profile{Name: "off"}
	}
	return p
}

var (
	current     atomic.Pointer[Governor]
	initOnce    sync.Once
	reporterOne sync.Once
)

// Current 返回进程当前的节流器：最后一次 SetProfile 发布的那个；从未设置过时，
// 首次调用会按环境变量建一个。
func Current() *Governor {
	if g := current.Load(); g != nil {
		return g
	}
	initOnce.Do(func() {
		g := New(ProfileFromEnv())
		current.CompareAndSwap(nil, g)
		startReporter()
	})
	return current.Load()
}

// CurrentProfile 返回 Current 的档位。
func CurrentProfile() Profile { return Current().p }

// SetProfile 按 p 建一个新节流器并发布：新请求用它，在飞的请求仍用旧的。
func SetProfile(p Profile) *Governor {
	g := New(p)
	current.Store(g)
	startReporter()
	return g
}

// startReporter 启动进程级 ticker，每分钟打一行各主机的噪声计数。
func startReporter() {
	reporterOne.Do(func() {
		go func() {
			t := time.NewTicker(time.Minute)
			defer t.Stop()
			for range t.C {
				for _, l := range Current().Report() {
					log.Printf("%s", l)
				}
			}
		}()
	})
}

// Governor 持有每主机状态与全局并发闸。
type Governor struct {
	p      Profile
	global chan struct{}
	mu     sync.Mutex
	hosts  map[string]*hostState
}

type hostState struct {
	slots     chan struct{}
	tokens    float64
	last      time.Time
	notBefore time.Time // 429/503 退避结束时间
	sent      int
	inflight  int
	peakIn    int
	peakRPM   int
}

// New 按 p 建一个 Governor。
func New(p Profile) *Governor {
	return &Governor{p: p, global: make(chan struct{}, max(p.MaxGlobal, 1)), hosts: map[string]*hostState{}}
}

// Off 表示该档位不做任何节流。
func (g *Governor) Off() bool { return g.p.RPS <= 0 }

// Profile 返回该 Governor 的档位。
func (g *Governor) Profile() Profile { return g.p }

// HostKey 是小写主机名；非默认端口时带端口。
func HostKey(u *url.URL) string {
	h, p := strings.ToLower(u.Hostname()), u.Port()
	if p == "" || (u.Scheme == "http" && p == "80") || (u.Scheme == "https" && p == "443") {
		return h
	}
	return net.JoinHostPort(h, p)
}

func (g *Governor) jitterBound() time.Duration {
	if g.p.RPS <= 0 {
		return 0
	}
	return min(time.Duration(g.p.Jitter/g.p.RPS*float64(time.Second)), MaxJitter)
}

func (g *Governor) jitter() time.Duration {
	b := g.jitterBound()
	if b <= 0 {
		return 0
	}
	return rand.N(b + 1)
}

func (g *Governor) host(key string) *hostState {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := g.hosts[key]
	if h == nil {
		h = &hostState{slots: make(chan struct{}, max(g.p.MaxPerHost, 1)), tokens: float64(g.p.Burst), last: time.Now()}
		g.hosts[key] = h
	}
	return h
}

// acquire 依次等待：主机并发槽 → 主机令牌（或退避结束）→ 抖动 → 全局并发槽。
// 全局槽最后取，避免一个在等令牌的主机白占全局名额。
func (g *Governor) acquire(ctx context.Context, key string) (release func(), err error) {
	h := g.host(key)
	select {
	case h.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err = sleep(ctx, g.reserve(h)+g.jitter()); err == nil {
		select {
		case g.global <- struct{}{}:
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	if err != nil {
		<-h.slots
		return nil, err
	}
	g.mu.Lock()
	h.sent++
	h.inflight++
	h.peakIn = max(h.peakIn, h.inflight)
	g.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			h.inflight--
			g.mu.Unlock()
			<-g.global
			<-h.slots
		})
	}, nil
}

// reserve 从桶里取一个令牌，返回需要等待多久。
func (g *Governor) reserve(h *hostState) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	h.tokens = min(float64(g.p.Burst), h.tokens+now.Sub(h.last).Seconds()*g.p.RPS) - 1
	h.last = now
	wait := time.Duration(-h.tokens/g.p.RPS*float64(time.Second)) // 令牌欠账要等
	if nb := h.notBefore.Sub(now); nb > wait {
		wait = nb
	}
	return max(wait, 0)
}

// backoff 计算 429/503 后要等多久：优先 Retry-After（秒或 HTTP 日期），
// 否则 BaseDelay 按重试次数翻倍，封顶 MaxDelay。ok=false 表示 Retry-After
// 要求等待的时间超过 MaxDelay（这种情况不重试，直接返回响应）。
func (g *Governor) backoff(h http.Header, attempt int) (d time.Duration, ok bool) {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
		maxSec := int64(g.p.MaxDelay / time.Second)
		if maxSec < 0 {
			maxSec = 0
		}
		if n > maxSec {
			return 0, false
		}
		return time.Duration(n) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		until := time.Until(t)
		return max(until, 0), until <= g.p.MaxDelay
	}
	if d = g.p.BaseDelay << attempt; d <= 0 || d > g.p.MaxDelay {
		d = g.p.MaxDelay
	}
	return d, true
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Report 返回每台活跃主机一行噪声统计，并把当前分钟清零。
func (g *Governor) Report() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var out []string
	for key, h := range g.hosts {
		if h.sent == 0 {
			continue
		}
		h.peakRPM = max(h.peakRPM, h.sent)
		out = append(out, "[egress] profile="+g.p.Name+" host="+key+
			" rpm="+strconv.Itoa(h.sent)+" peak_rpm="+strconv.Itoa(h.peakRPM)+
			" peak_inflight="+strconv.Itoa(h.peakIn))
		h.sent, h.peakIn = 0, h.inflight
	}
	sort.Strings(out)
	return out
}

// HostNoise 是单台主机的噪声计数（给接口/页面用）。
type HostNoise struct {
	Host         string `json:"host"`
	RPM          int    `json:"rpm"`
	PeakRPM      int    `json:"peak_rpm"`
	PeakInflight int    `json:"peak_inflight"`
	Inflight     int    `json:"inflight"`
}

// Snapshot 返回每台主机的计数（不重置分钟窗口）。
func (g *Governor) Snapshot() []HostNoise {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := []HostNoise{}
	for key, h := range g.hosts {
		if h.sent == 0 && h.inflight == 0 && h.peakRPM == 0 {
			continue
		}
		out = append(out, HostNoise{Host: key, RPM: h.sent, PeakRPM: max(h.peakRPM, h.sent),
			PeakInflight: h.peakIn, Inflight: h.inflight})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Host < out[j].Host })
	return out
}

// Do 把一个"不属于我们 HTTP client"的请求纳入节流（例如 WebFetch）：只限
// 每主机的速率、抖动与并发，不重试也不缓存。
func Do[T any](g *Governor, ctx context.Context, u *url.URL, fn func() (T, error)) (T, error) {
	if g == nil || g.Off() {
		return fn()
	}
	release, err := g.acquire(ctx, HostKey(u))
	if err != nil {
		var zero T
		return zero, err
	}
	defer release()
	return fn()
}

// Transport 返回受 g 节流的 RoundTripper。namespace 用于日志区分来源
// （自定义工具的 key、"enrich" 等）。
func (g *Governor) Transport(namespace string, base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	if g.Off() {
		return base
	}
	return &transport{g: g, ns: namespace, base: base}
}

// Dynamic 返回一个"每次请求都取当前档位"的 RoundTripper，供建一次长期复用的
// client 使用：之后 SetProfile 对它的下一个请求立即生效。
func Dynamic(namespace string, base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return dynamicTransport{ns: namespace, base: base}
}

type dynamicTransport struct {
	ns   string
	base http.RoundTripper
}

func (d dynamicTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return Current().Transport(d.ns, d.base).RoundTrip(req)
}

type transport struct {
	g    *Governor
	ns   string
	base http.RoundTripper
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if ua := t.g.p.UserAgent; ua != "" && req.Header.Get("User-Agent") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", ua)
	}
	host := HostKey(req.URL)
	for attempt := 0; ; attempt++ {
		release, err := t.g.acquire(req.Context(), host)
		if err != nil {
			return nil, err
		}
		resp, err := t.base.RoundTrip(req)
		if err != nil {
			release()
			return nil, err
		}
		resp.Body = &releaseBody{resp.Body, release}
		if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusServiceUnavailable {
			return resp, nil
		}
		d, ok := t.g.backoff(resp.Header, attempt)
		t.g.mu.Lock()
		if h := t.g.hosts[host]; h != nil {
			if until := time.Now().Add(min(d, t.g.p.MaxDelay)); until.After(h.notBefore) {
				h.notBefore = until
			}
		}
		t.g.mu.Unlock()
		idempotent := req.Method == http.MethodGet || req.Method == http.MethodHead || req.Method == http.MethodOptions
		hasBody := req.Body != nil && req.Body != http.NoBody
		if !ok || !idempotent || hasBody || attempt >= t.g.p.MaxRetries {
			return resp, nil
		}
		// 重试前把这个响应体读掉并关闭，槽位随之释放。
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
	}
}

type releaseBody struct {
	io.ReadCloser
	release func()
}

func (b *releaseBody) Close() error {
	err := b.ReadCloser.Close()
	b.release()
	return err
}
