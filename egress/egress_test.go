package egress

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// off 档位必须严格直通：请求数与耗时都不能被改动。
func TestOffIsPassthrough(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	g := New(Profile{Name: "off"})
	if !g.Off() {
		t.Fatal("零值档位应为 off")
	}
	client := &http.Client{Transport: g.Transport("test", nil)}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("直通应只发一次，实际 %d", hits)
	}
}

// quiet 档位下并发被压到 MaxPerHost：同时发 6 个请求，服务端观察到的并发峰值不应超过上限。
func TestConcurrencyCap(t *testing.T) {
	var inflight, peak int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&inflight, 1)
		for {
			p := atomic.LoadInt32(&peak)
			if n <= p || atomic.CompareAndSwapInt32(&peak, p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&inflight, -1)
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	p := Profiles["quiet"]
	g := New(p)
	client := &http.Client{Transport: g.Transport("test", nil)}

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Get(srv.URL)
			if err == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&peak); got > int32(p.MaxPerHost) {
		t.Fatalf("并发峰值 %d 超过档位上限 %d", got, p.MaxPerHost)
	}
}

// 429 + Retry-After 应触发一次重试（GET 幂等）。
func TestRetryOn429(t *testing.T) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&n, 1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, "second")
	}))
	defer srv.Close()

	g := New(Profile{Name: "test", RPS: 100, Burst: 100, MaxPerHost: 2, MaxGlobal: 4,
		MaxRetries: 2, BaseDelay: 10 * time.Millisecond, MaxDelay: time.Second})
	client := &http.Client{Transport: g.Transport("test", nil)}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "second" {
		t.Fatalf("应重试后拿到第二次响应，实际 %q (status=%d)", body, resp.StatusCode)
	}
	if atomic.LoadInt32(&n) != 2 {
		t.Fatalf("应恰好请求 2 次，实际 %d", n)
	}
}

// 非幂等方法（POST）遇到 429 不得重试。
func TestNoRetryOnPOST(t *testing.T) {
	var n int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()

	g := New(Profile{Name: "test", RPS: 100, Burst: 100, MaxPerHost: 2, MaxGlobal: 4,
		MaxRetries: 3, BaseDelay: 5 * time.Millisecond, MaxDelay: time.Second})
	client := &http.Client{Transport: g.Transport("test", nil)}
	resp, err := client.Post(srv.URL, "text/plain", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if atomic.LoadInt32(&n) != 1 {
		t.Fatalf("POST 不应重试，实际请求 %d 次", n)
	}
}

// 档位名解析：off/quiet/balanced/aggressive 与未知值的口径。
func TestProfileByName(t *testing.T) {
	for _, name := range []string{"off", "quiet", "balanced", "aggressive", "QUIET"} {
		if _, ok := ProfileByName(name); !ok {
			t.Errorf("%q 应被识别", name)
		}
	}
	if _, ok := ProfileByName("nonsense"); ok {
		t.Error("未知档位应返回 ok=false")
	}
	if p := ProfileFromEnv(); p.RPS != 0 {
		t.Errorf("未设置环境变量时应为 off，实际 %+v", p)
	}
}

// HostKey 的口径：默认端口省略、非默认端口保留。
func TestHostKey(t *testing.T) {
	cases := map[string]string{
		"http://Example.COM/":     "example.com",
		"https://example.com:443": "example.com",
		"http://example.com:8080": "example.com:8080",
		"https://a.b.c:8443/x":    "a.b.c:8443",
	}
	for raw, want := range cases {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := HostKey(u); got != want {
			t.Errorf("HostKey(%s)=%s，期望 %s", raw, got, want)
		}
	}
}

// Snapshot 应能反映发送计数。
func TestSnapshot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	g := New(Profile{Name: "test", RPS: 100, Burst: 100, MaxPerHost: 2, MaxGlobal: 4})
	client := &http.Client{Transport: g.Transport("test", nil)}
	for i := 0; i < 3; i++ {
		resp, err := client.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	snap := g.Snapshot()
	if len(snap) != 1 || snap[0].RPM < 3 {
		t.Fatalf("Snapshot 应记录到 >=3 次发送，实际 %+v", snap)
	}
}

// Do 在 off 档位下直接执行；在开启档位下纳入节流且不改变结果。
func TestDo(t *testing.T) {
	u, _ := url.Parse("http://example.com/x")
	g := New(Profile{Name: "off"})
	v, err := Do(g, context.Background(), u, func() (string, error) { return "v", nil })
	if err != nil || v != "v" {
		t.Fatalf("off 档位应直通: v=%q err=%v", v, err)
	}

	g2 := New(Profile{Name: "t", RPS: 100, Burst: 10, MaxPerHost: 1, MaxGlobal: 2})
	v2, err := Do(g2, context.Background(), u, func() (string, error) { return "w", nil })
	if err != nil || v2 != "w" {
		t.Fatalf("开启档位也应返回结果: v=%q err=%v", v2, err)
	}
}
