// Command artex runs the ARTEX backend: the dual SQLite graph stores,
// the event-driven exploration engine, and the JSON HTTP API consumed by the
// shadcn/ui frontend.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/jaykwok/artex/agent"
	"github.com/jaykwok/artex/config"
	"github.com/jaykwok/artex/egress"
	"github.com/jaykwok/artex/internal/procjob"
	"github.com/jaykwok/artex/pathguard"
	"github.com/jaykwok/artex/selfupdate"
	"github.com/jaykwok/artex/server"
)

// version is the build version, injected at release time via
// -ldflags "-X main.version=<tag>". Defaults to "dev" for local builds.
var version = "dev"

const banner = `
    _    ____ _____ _______  __
   / \  |  _ \_   _| ____\ \/ /
  / _ \ | |_) || | |  _|  \  /
 / ___ \|  _ < | | | |___ /  \
/_/   \_\_| \_\|_| |_____/_/\_\
`

// printBanner writes the startup banner + version/runtime info to stdout.
func printBanner(addr string) {
	fmt.Print(banner)
	fmt.Println("  AI 自主渗透测试系统")
	fmt.Printf("  版本 %s  ·  %s/%s  ·  %s  ·  监听 %s\n",
		version, runtime.GOOS, runtime.GOARCH, runtime.Version(), addr)
	if u := browserURL(addr); u != "" && server.HasEmbeddedUI {
		fmt.Printf("  访问 %s\n", u)
	}
	fmt.Println()
}

// main only maps run's result onto the process exit code. The exit code is part
// of the update protocol — the supervising start script reads it to decide
// whether to relaunch us (see selfupdate.ExitRestart) — so the body has to live
// in a function that can *return* rather than os.Exit past its own defers.
func main() {
	os.Exit(run())
}

func run() int {
	var (
		resetPassword = flag.Bool("reset-password", false, "reset admin password from stdin and exit")
		addr          = flag.String("addr", ":8787", "HTTP listen address")
		dataDir       = flag.String("data", filepath.Join(config.BaseDir(), "data"), "data directory for SQLite stores (default: data/ next to the executable)")
		proxy         = flag.String("proxy", "127.0.0.1:8788", "traffic recording proxy address (empty to disable)")
		openUI        = flag.Bool("open", server.HasEmbeddedUI, "automatically open web UI in default browser on startup (use -open=false to disable)")
	)
	flag.Parse()
	if *resetPassword {
		if err := resetAdminPassword(*dataDir, os.Stdin); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("管理员密码已重置")
		return 0
	}

	// hand the build version to the server package so GET /api/health can report it
	// to the frontend top bar.
	server.BuildVersion = version

	printBanner(*addr)

	// capture backend logs into the in-memory sink (still to stderr) so the /logs
	// page can show a live log stream. Do this first, to catch startup logs too.
	server.StartLogCapture()

	// Put this process into a Windows kill-on-close Job Object: every shell a tool
	// call spawns (cmd → powershell → curl / scanner / MCP client …) is a member, so
	// the kernel tears the whole tree down when ARTEX exits — including the paths
	// where no Go code gets to run (taskkill /F, crash, Task Manager "End task").
	// Without it, a stalled tool call leaves orphans behind that keep burning CPU and
	// RAM (see internal/procjob for the incident that motivated this).
	if msg, err := procjob.Attach(); err != nil {
		log.Printf("[procjob] 未挂入 kill-on-close job: %v（异常退出时子进程可能残留；换成直接启动 exe 通常可解决）", err)
	} else {
		log.Printf("[procjob] %s", msg)
	}

	// Self-update bootstrap: swap in a staged binary, or count a post-swap boot
	// attempt and roll back if the new build keeps dying. Must run before we open
	// the stores or bind a port — this may end with "exit and let the start script
	// relaunch me", and there is no point paying for either first.
	// ARNOEX local fork: built-in self-update is disabled. Do not execute the
	// legacy staged-binary bootstrap (artex.new / artex.old swap or rollback).
	action, upState := selfupdate.Continue, selfupdate.State{}
	server.SetBootUpdateState(upState)
	if action == selfupdate.Restart {
		return selfupdate.ExitRestart
	}

	// surface which config file the binary reads (absolute, so `go run`'s relative
	// "config.json" — resolved against the CWD — is unambiguous).
	cfgPath := config.Path()
	if abs, e := filepath.Abs(cfgPath); e == nil {
		cfgPath = abs
	}
	if _, e := os.Stat(cfgPath); e == nil {
		log.Printf("[config] 配置文件: %s", cfgPath)
	} else {
		log.Printf("[config] 配置文件: %s (不存在 — 使用默认 SQLite 数据库)", cfgPath)
	}

	// 平台秘密边界（移植自 reArtex/pathguard）：把本实例的控制面文件清单登记给
	// 守卫层，agent 的 Read/Grep/Bash 之后一律碰不到 jwt.key / CA 私钥 / 主库。
	// 必须在这里初始化——晚于任何工具调用就没有意义了。
	pathguard.SetBaseDir(config.BaseDir())
	log.Printf("[guard] 平台秘密保护已启用（base=%s）", config.BaseDir())

	// 出口节流档位（移植自 BaaRai/ARTEX egress）：默认 off = 严格直通，行为不变；
	// 需要防 WAF/风控时设 ARTEX_NOISE_PROFILE=quiet|balanced|aggressive。
	ep := egress.ProfileFromEnv()
	egress.SetProfile(ep)
	if ep.RPS > 0 {
		log.Printf("[egress] 出口节流档位=%s rps=%.1f 每主机并发=%d 全局并发=%d", ep.Name, ep.RPS, ep.MaxPerHost, ep.MaxGlobal)
	} else {
		log.Printf("[egress] 出口节流=off（直通；如需防封禁设 ARTEX_NOISE_PROFILE=quiet|balanced|aggressive）")
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, shutdown := shutdownContext(sigCtx)
	defer shutdown(agent.AbortShutdown)

	mgr, err := server.NewManager(*dataDir, *proxy)
	if err != nil {
		log.Fatalf("open stores: %v", err)
	}
	defer mgr.Close()

	// 为升级前入库的漏洞补建确定性回归 spec（移植自 Pojun）：schema 已建好、服务器
	// 还没起，此刻补建不与人抢写锁。幂等——已有 spec 的漏洞跳过。
	if n, err := mgr.PG().BackfillFindingRegressions(); err != nil {
		log.Printf("[regression] 历史漏洞回归 spec 补建失败（不影响启动）: %v", err)
	} else if n > 0 {
		log.Printf("[regression] 已为 %d 条历史漏洞补建确定性回归 spec", n)
	}

	// Surviving this long means a freshly swapped-in build actually works, so drop
	// the upgrade marker and stop counting attempts. Until it fires, every boot
	// increments the count and a build that keeps dying gets rolled back.
	settle := time.AfterFunc(selfupdate.SettleDelay, selfupdate.Settle)
	defer settle.Stop()

	skillDir := config.SkillDir()
	if abs, err := filepath.Abs(skillDir); err == nil {
		skillDir = abs
	}
	log.Printf("[config] skill 目录: %s", skillDir)
	srv := server.New(ctx, mgr, skillDir, *dataDir, config.BaseDir())
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           server.SlowLogMiddleware(server.SSEGate(server.ResponseCacheMiddleware(server.GzipMiddleware(server.ETagMiddleware(srv.Handler()))))),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen %s: %v", *addr, err)
	}
	boundAddr := ln.Addr().String()
	go func() {
	log.Printf("ARNOEX %s backend listening on %s (data=%s, workers=%d)", version, *addr, *dataDir, mgr.Workers())
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()
	if shouldAutoOpenBrowser(*openUI, upState) {
		if u := browserURL(boundAddr); u != "" {
			log.Printf("[ui] 正在打开浏览器: %s", u)
			openBrowser(u)
		}
	}

	// Two ways out: a signal (normal stop → exit 0, the start script stops looping)
	// or a staged update / rollback (→ exit 75, the script relaunches us and the
	// bootstrap above installs the new build).
	code := 0
	select {
	case <-ctx.Done():
	case <-server.RestartRequested():
		code = selfupdate.ExitRestart
		shutdown(agent.AbortShutdown)
	}

	log.Println("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	return code
}

// shutdownContext deliberately does not derive from signalCtx. If it did, the
// parent's plain context.Canceled could win the race before AbortShutdown was
// attached to the child, losing the diagnostic cause in every running Agent.
func shutdownContext(signalCtx context.Context) (context.Context, context.CancelCauseFunc) {
	ctx, shutdown := context.WithCancelCause(context.Background())
	go func() {
		select {
		case <-signalCtx.Done():
			shutdown(agent.AbortShutdown)
		case <-ctx.Done():
		}
	}()
	return ctx, shutdown
}
