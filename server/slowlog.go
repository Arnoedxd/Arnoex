package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// slowLogEnabled 由环境变量 ARTEX_SLOWLOG=1 打开。
//
// 排查「页面全部挂起」时需要知道连接被哪些 handler 占住。这个中间件把耗时
// 超过阈值的请求追加到 data/slow-requests.log，便于定位卡死的接口。
// 默认关闭，不产生任何额外开销。
var slowLogEnabled = os.Getenv("ARTEX_SLOWLOG") == "1"

const slowThreshold = 1500 * time.Millisecond

var (
	slowLogMu   sync.Mutex
	slowLogPath = filepath.Join("data", "slow-requests.log")

	inflightMu sync.Mutex
	inflight   = map[string]int{}
)

// InflightSnapshot 返回「进行中请求」的路径计数，供诊断端点读取。
func InflightSnapshot() map[string]int {
	inflightMu.Lock()
	defer inflightMu.Unlock()
	out := make(map[string]int, len(inflight))
	for k, v := range inflight {
		out[k] = v
	}
	return out
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(p []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(p)
}

func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// SlowLogMiddleware 记录慢请求。默认关闭，零开销。
func SlowLogMiddleware(next http.Handler) http.Handler {
	if !slowLogEnabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.Path
		inflightMu.Lock()
		inflight[key]++
		inflightMu.Unlock()
		defer func() {
			inflightMu.Lock()
			inflight[key]--
			if inflight[key] <= 0 {
				delete(inflight, key)
			}
			inflightMu.Unlock()
		}()

		sw := &statusWriter{ResponseWriter: w}
		t0 := time.Now()
		next.ServeHTTP(sw, r)
		dt := time.Since(t0)

		if dt < slowThreshold {
			return
		}

		path := r.URL.Path
		if r.URL.RawQuery != "" {
			path += "?" + r.URL.RawQuery
		}
		if len(path) > 52 {
			path = path[:52]
		}

		slowLogMu.Lock()
		defer slowLogMu.Unlock()
		f, err := os.OpenFile(slowLogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return
		}
		defer f.Close()
		fmt.Fprintf(f, "%s %-6s %-52s %6d ms status=%d inflight=%d\n",
			time.Now().Format("2006-01-02 15:04:05"), r.Method, path,
			dt.Milliseconds(), sw.status, len(InflightSnapshot()))
	})
}
