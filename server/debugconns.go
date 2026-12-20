package server

import (
	"net/http"
	"runtime"
	"time"
	"unicode/utf8"

	"github.com/Arnoedxd/Arnoex/internal/einoruntime/middleware"
)

// processStart is used only by diagnostics to report lightweight uptime.
var processStart = time.Now()

// debugConns 输出当前连接与请求诊断信息。
//
// 用于排查「页面停留久了全部挂起」：如果 SSE 数量逼近浏览器 6 连接上限，
// 或者某个 handler 的 inflight 一直不降，就能直接定位。附带运行时内存/GC
// 概况与当前 SkillCatalog 规模，便于观察性能与模型上下文开销。
func (s *Server) debugConns(w http.ResponseWriter, r *http.Request) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	skillCatalog := map[string]any{"entries": 0, "description_chars": 0}
	if entries, err := middleware.ScanSkillDir(s.skillDir, nil); err != nil {
		skillCatalog["error"] = err.Error()
	} else {
		descChars := 0
		for _, e := range entries {
			descChars += utf8.RuneCountInString(e.Description)
		}
		skillCatalog["entries"] = len(entries)
		skillCatalog["description_chars"] = descChars
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"sse":        SSESnapshot(),
		"sse_count":  len(SSESnapshot()),
		"inflight":   InflightSnapshot(),
		"goroutines": runtime.NumGoroutine(),
		"slowlog_on": slowLogEnabled,
		"runtime": map[string]any{
			"go_version":       runtime.Version(),
			"num_cpu":          runtime.NumCPU(),
			"gomaxprocs":       runtime.GOMAXPROCS(0),
			"heap_alloc_bytes": ms.HeapAlloc,
			"heap_objects":     ms.HeapObjects,
			"sys_bytes":        ms.Sys,
			"num_gc":           ms.NumGC,
			"uptime_seconds":   int64(time.Since(processStart).Seconds()),
		},
		"skills": skillCatalog,
	})
}
