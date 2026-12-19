package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestETagMiddleware_304(t *testing.T) {
	body := []byte(`{"assets":[1,2,3]}`)
	h := ETagMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))

	// 第一次：200 + ETag
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest("GET", "/api/tasks/1/intent-assets", nil)
	h.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("第一次应 200，实际 %d", rec1.Code)
	}
	etag := rec1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("第一次应返回 ETag")
	}
	if rec1.Body.Len() != len(body) {
		t.Fatalf("第一次 body 长度应为 %d，实际 %d", len(body), rec1.Body.Len())
	}

	// 第二次：带 If-None-Match，应 304 且 body 为空
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/api/tasks/1/intent-assets", nil)
	req2.Header.Set("If-None-Match", etag)
	h.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusNotModified {
		t.Fatalf("第二次应 304，实际 %d", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Fatalf("304 响应体应为空，实际 %d 字节", rec2.Body.Len())
	}
}

func TestETagMiddleware_EtagChanges(t *testing.T) {
	n := 0
	h := ETagMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			w.Write([]byte(`{"v":1}`))
		} else {
			w.Write([]byte(`{"v":2}`))
		}
	}))

	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, httptest.NewRequest("GET", "/api/tasks/1/stats", nil))
	etag1 := rec1.Header().Get("ETag")

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "/api/tasks/1/stats", nil)
	req2.Header.Set("If-None-Match", etag1)
	h.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("内容变了应返回 200，实际 %d", rec2.Code)
	}
	if rec2.Header().Get("ETag") == etag1 {
		t.Fatal("内容变了 ETag 应该不同")
	}
}

func TestETagMiddleware_SkipsOtherPaths(t *testing.T) {
	h := ETagMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":true}`))
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/health", nil))

	if rec.Header().Get("ETag") != "" {
		t.Fatal("非白名单路径不应加 ETag")
	}
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatal("非白名单路径应正常透传")
	}
}

func TestETagMiddleware_NoETagOnError(t *testing.T) {
	h := ETagMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"not found"}`))
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/tasks/1/intents", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("应透传 404，实际 %d", rec.Code)
	}
	if rec.Header().Get("ETag") != "" {
		t.Fatal("错误响应不应加 ETag")
	}
	if rec.Body.String() != `{"error":"not found"}` {
		t.Fatalf("错误 body 应透传，实际 %q", rec.Body.String())
	}
}
