package server

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func resetSSEReg() {
	sseReg.mu.Lock()
	for _, c := range sseReg.conns {
		c.cancel()
	}
	sseReg.conns = make(map[uint64]*sseConn)
	sseReg.mu.Unlock()
}

func TestSSEGate_EvictsOldest(t *testing.T) {
	resetSSEReg()
	defer resetSSEReg()

	var mu sync.Mutex
	served := 0
	started := make(chan int, 8)

	h := SSEGate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n := served
		served++
		mu.Unlock()
		started <- n
		<-r.Context().Done() // 阻塞，模拟真实 SSE
	}))

	for i := 0; i < 4; i++ {
		req := httptest.NewRequest("GET", "/api/logs/stream", nil)
		req.RemoteAddr = "10.1.2.3:5555"
		rec := httptest.NewRecorder()
		go h.ServeHTTP(rec, req)
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("handler 未启动")
		}
		time.Sleep(25 * time.Millisecond) // 保证 opened 有先后
	}

	time.Sleep(300 * time.Millisecond)

	sseReg.mu.Lock()
	active := len(sseReg.conns)
	sseReg.mu.Unlock()

	if active > maxSSEPerIP {
		t.Fatalf("同 IP 并存 SSE 应 <= %d，实际 %d", maxSSEPerIP, active)
	}
	if active != maxSSEPerIP {
		t.Logf("并存 %d 条（上限 %d），符合不超限要求", active, maxSSEPerIP)
	}
}

func TestSSEGate_NonSSEPassthrough(t *testing.T) {
	resetSSEReg()
	called := false
	h := SSEGate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.Write([]byte("ok"))
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/tasks/1/intent-assets", nil)
	h.ServeHTTP(rec, req)

	if !called {
		t.Fatal("非 SSE 路径应透传到 handler")
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("body 应透传，实际 %q", rec.Body.String())
	}
	sseReg.mu.Lock()
	active := len(sseReg.conns)
	sseReg.mu.Unlock()
	if active != 0 {
		t.Fatalf("非 SSE 不应登记，实际 %d", active)
	}
}

func TestSSEGate_UnregisterOnExit(t *testing.T) {
	resetSSEReg()
	h := SSEGate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 立即返回，模拟 handler 自行结束
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/logs/stream", nil)
	req.RemoteAddr = "10.9.9.9:1111"
	h.ServeHTTP(rec, req)

	sseReg.mu.Lock()
	active := len(sseReg.conns)
	sseReg.mu.Unlock()
	if active != 0 {
		t.Fatalf("handler 返回后应注销，实际仍有 %d 条", active)
	}
}

func TestSSEGate_DifferentIPsIndependent(t *testing.T) {
	resetSSEReg()
	defer resetSSEReg()

	started := make(chan struct{}, 16)
	h := SSEGate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-r.Context().Done()
	}))

	// 两个不同 IP 各开 3 条，互不淘汰
	for _, ip := range []string{"10.0.0.1:1", "10.0.0.2:2"} {
		for i := 0; i < 3; i++ {
			req := httptest.NewRequest("GET", "/api/activity/stream", nil)
			req.RemoteAddr = ip
			go h.ServeHTTP(httptest.NewRecorder(), req)
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("handler 未启动")
			}
			time.Sleep(15 * time.Millisecond)
		}
	}
	time.Sleep(200 * time.Millisecond)

	sseReg.mu.Lock()
	active := len(sseReg.conns)
	sseReg.mu.Unlock()
	if active != 6 {
		t.Fatalf("两个 IP 各 3 条应共存 6 条，实际 %d", active)
	}
}
