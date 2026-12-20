#!/usr/bin/env python3
"""Isolated browser smoke test for ARNOEX audit/trace UI.

Prerequisites:
  - a binary built with `-tags embedui` and current web/out assets
  - Python Playwright with a Chromium executable

Example:
  python scripts/e2e_trace_smoke.py --exe .tmp/arnoex-e2e.exe

The script starts the binary with ARNOEX_DB_PATH and ARNOEX_CONFIG pointed inside
a temporary directory, so it never opens the repository's production database.
"""

from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path


def http_json(url: str, method: str = "GET", body: dict | None = None, token: str = "") -> dict:
    data = None
    headers = {}
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            raw = resp.read()
            return json.loads(raw.decode("utf-8")) if raw else {}
    except urllib.error.HTTPError as exc:
        detail = exc.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"{method} {url} -> {exc.code}: {detail}") from exc


def find_chromium() -> str | None:
    env_path = os.environ.get("PLAYWRIGHT_CHROMIUM_EXECUTABLE", "").strip()
    if env_path and Path(env_path).exists():
        return env_path
    local = os.environ.get("LOCALAPPDATA", "")
    if local:
        root = Path(local) / "ms-playwright"
        candidates = sorted(
            root.glob("chromium_headless_shell-*/**/chrome-headless-shell.exe"),
            key=lambda p: p.stat().st_mtime,
            reverse=True,
        )
        if candidates:
            return str(candidates[0])
        candidates = sorted(
            root.glob("chromium-*/**/chrome.exe"),
            key=lambda p: p.stat().st_mtime,
            reverse=True,
        )
        if candidates:
            return str(candidates[0])
    return None


def wait_health(base: str, timeout: float = 15.0) -> None:
    deadline = time.time() + timeout
    last = ""
    while time.time() < deadline:
        try:
            data = http_json(base + "/api/health")
            if data.get("ok"):
                return
            last = str(data)
        except Exception as exc:  # noqa: BLE001
            last = str(exc)
        time.sleep(0.25)
    raise RuntimeError(f"server did not become healthy: {last}")


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--exe", default=".tmp/arnoex-e2e.exe", help="embedded-UI binary path")
    parser.add_argument("--port", type=int, default=18879)
    parser.add_argument("--screenshot", default="output/playwright/trace-e2e.png")
    args = parser.parse_args()

    repo = Path(__file__).resolve().parent.parent
    exe = (repo / args.exe).resolve()
    if not exe.exists():
        print(f"binary not found: {exe}\nbuild with: go build -tags embedui -o .tmp/arnoex-e2e.exe ./cmd/arnoex", file=sys.stderr)
        return 2

    try:
        from playwright.sync_api import sync_playwright
    except Exception as exc:  # noqa: BLE001
        print(f"Python Playwright is required: {exc}", file=sys.stderr)
        return 2

    tmpdir = Path(tempfile.mkdtemp(prefix="arnoex-e2e-"))
    proc = None
    try:
        db_path = tmpdir / "e2e.sqlite"
        cfg_path = tmpdir / "missing-config.json"
        env = os.environ.copy()
        env["ARNOEX_DB_PATH"] = str(db_path)
        env["ARNOEX_CONFIG"] = str(cfg_path)
        log_out = open(tmpdir / "server.out.log", "wb")
        log_err = open(tmpdir / "server.err.log", "wb")
        proc = subprocess.Popen(
            [str(exe), "-addr", f"127.0.0.1:{args.port}", "-data", str(tmpdir), "-proxy=", "-open=false"],
            cwd=str(tmpdir),
            env=env,
            stdout=log_out,
            stderr=log_err,
        )
        base = f"http://127.0.0.1:{args.port}"
        wait_health(base)

        status = http_json(base + "/api/auth/status")
        if status.get("initialized"):
            raise RuntimeError("fresh isolated database unexpectedly reports initialized auth")
        init = http_json(base + "/api/auth/init", "POST", {"password": "E2eTestPass123!"})
        token = init.get("token", "")
        if not token:
            login = http_json(base + "/api/auth/login", "POST", {"username": "Arnoex", "password": "E2eTestPass123!"})
            token = login.get("token", "")
        if not token:
            raise RuntimeError("failed to obtain auth token")
        task = http_json(
            base + "/api/tasks",
            "POST",
            {
                "name": "e2e audit smoke",
                "description": "e2e task",
                "goal": "[targetless] 针对本地测试夹具的审计与溯源页面进行冒烟验证，成功标准为页面可加载任务审计事件、检查点操作与能力列表正常显示。",
                "seed_first_intent": False,
            },
            token,
        )
        task_id = task["id"]
        trace = http_json(base + f"/api/tasks/{task_id}/trace", token=token)
        if trace.get("audit_count", 0) < 1 or trace.get("task", {}).get("mode") != "pentest":
            raise RuntimeError(f"unexpected trace payload: {trace}")

        errors: list[str] = []
        with sync_playwright() as pw:
            launch_kwargs: dict = {"headless": True}
            chromium = find_chromium()
            if chromium:
                launch_kwargs["executable_path"] = chromium
            browser = pw.chromium.launch(**launch_kwargs)
            ctx = browser.new_context(viewport={"width": 1440, "height": 1000})
            ctx.add_init_script(
                "localStorage.setItem('arnoex_token', "
                + json.dumps(token)
                + "); document.cookie='arnoex_token='+encodeURIComponent("
                + json.dumps(token)
                + ")+'; path=/';"
            )
            page = ctx.new_page()
            page.on("console", lambda m: errors.append(m.text) if m.type == "error" else None)
            page.on("pageerror", lambda e: errors.append(str(e)))

            page.goto(f"{base}/system/trace?task={task_id}", wait_until="networkidle")
            page.wait_for_timeout(700)
            body = page.inner_text("body")
            if "审计与溯源" not in body or "e2e audit smoke" not in body:
                raise RuntimeError("trace page did not load the selected task")
            page.get_by_role("tab", name="检查点").click()
            page.wait_for_timeout(250)
            page.get_by_role("button", name="创建签名检查点").click()
            page.wait_for_timeout(900)
            if "签名检查点" not in page.inner_text("body"):
                raise RuntimeError("checkpoint section missing after create")
            # Create enough additional checkpoints to exercise the 50-item page
            # and the frontend "load more checkpoints" cursor flow.
            for _ in range(54):
                http_json(base + "/api/audit/checkpoint", "POST", token=token)
            page.reload(wait_until="networkidle")
            page.wait_for_timeout(800)
            page.get_by_role("tab", name="检查点").click()
            page.wait_for_timeout(300)
            load_more_cp = page.get_by_role("button", name="加载更多检查点")
            if load_more_cp.count() != 1:
                raise RuntimeError("load-more checkpoints button missing")
            load_more_cp.click()
            page.wait_for_timeout(700)
            if page.get_by_role("button", name="加载更多检查点").count() != 0:
                raise RuntimeError("load-more checkpoints button should disappear after final page")
            cp_filter = page.get_by_label("筛选签名检查点")
            cp_filter.fill("999999")
            page.wait_for_timeout(250)
            if "没有匹配的检查点" not in page.inner_text("body"):
                raise RuntimeError("checkpoint text filter empty state missing")
            if "cp_filter=999999" not in page.url:
                raise RuntimeError("checkpoint filter was not synced to the URL")
            cp_filter.fill("")
            page.wait_for_timeout(250)
            if "没有匹配的检查点" in page.inner_text("body"):
                raise RuntimeError("clearing checkpoint filter did not restore checkpoints")
            cp_since = page.get_by_label("检查点起始时间")
            cp_since.fill("2030-01-01T00:00")
            page.wait_for_timeout(250)
            if "没有匹配的检查点" not in page.inner_text("body"):
                raise RuntimeError("checkpoint time filter did not hide old checkpoints")
            if "cp_since=2030-01-01T00" not in page.url:
                raise RuntimeError("checkpoint time filter was not synced to the URL")
            cp_since.fill("")
            page.wait_for_timeout(250)
            if "没有匹配的检查点" in page.inner_text("body"):
                raise RuntimeError("clearing checkpoint time filter did not restore checkpoints")

            page.get_by_role("tab", name="审计事件").click()
            page.wait_for_timeout(250)
            chip = page.get_by_role("button", name="task.created", exact=True)
            if chip.count() != 1:
                raise RuntimeError("task.created filter chip missing")
            chip.click()
            page.wait_for_timeout(250)
            if page.locator("details").count() < 1:
                raise RuntimeError("task.created filter chip hid the matching event")
            if "event_filter=task.created" not in page.url:
                raise RuntimeError("event filter was not synced to the URL")
            page.get_by_role("button", name="全部", exact=True).click()
            page.wait_for_timeout(250)
            if page.locator("details").count() < 1:
                raise RuntimeError("clear-filter action hid task events")
            if "event_filter" in page.url:
                raise RuntimeError("cleared event filter remained in the URL")
            ev_since = page.get_by_label("审计事件起始时间")
            ev_since.fill("2030-01-01T00:00")
            page.wait_for_timeout(250)
            if "没有匹配的审计事件" not in page.inner_text("body"):
                raise RuntimeError("event time filter did not hide old events")
            if "event_since=2030-01-01T00" not in page.url:
                raise RuntimeError("event time filter was not synced to the URL")
            ev_since.fill("")
            page.wait_for_timeout(250)
            if "没有匹配的审计事件" in page.inner_text("body"):
                raise RuntimeError("clearing event time filter did not restore events")
            with page.expect_download() as task_csv_info:
                page.get_by_role("button", name="导出任务事件 CSV").click()
            task_csv_download = task_csv_info.value
            if task_csv_download.suggested_filename != f"arnoex-task-{task_id}-audit.csv":
                raise RuntimeError(f"unexpected task CSV filename: {task_csv_download.suggested_filename}")
            task_csv_text = Path(task_csv_download.path()).read_text(encoding="utf-8")
            if "event_type" not in task_csv_text.splitlines()[0] or "task.created" not in task_csv_text:
                raise RuntimeError("task CSV export missing task.created event")
            page.get_by_role("tab", name="模式与能力").click()
            page.wait_for_timeout(500)
            policy_body = page.inner_text("body")
            if "已注册标准外部攻击工具" not in policy_body or "oauth_probe" not in policy_body:
                raise RuntimeError("registered standard tools section missing")
            http_json(
                base + "/api/security/tool-capabilities/waf_probe",
                "PUT",
                {"domain": "external", "required_mode": "disabled", "note": "e2e disable"},
                token,
            )
            page.reload(wait_until="networkidle")
            page.wait_for_timeout(700)
            page.get_by_role("tab", name="模式与能力").click()
            page.wait_for_timeout(500)
            if "已禁用" not in page.inner_text("body"):
                raise RuntimeError("disabled capability badge not rendered")
            http_json(
                base + "/api/security/tool-capabilities/waf_probe",
                "PUT",
                {"domain": "external", "required_mode": "pentest", "note": "e2e restore"},
                token,
            )
            page.get_by_role("tab", name="全局事件").click()
            page.wait_for_timeout(700)
            global_body = page.inner_text("body")
            if "全局审计事件" not in global_body or "刷新全局事件" not in global_body:
                raise RuntimeError("global audit events tab header missing")
            if "audit.checkpoint.created" not in global_body:
                raise RuntimeError("global checkpoint event not shown")
            global_filter = page.get_by_label("筛选全局审计事件")
            global_filter.fill("audit.checkpoint.created")
            page.wait_for_timeout(250)
            if "global_filter=audit.checkpoint.created" not in page.url:
                raise RuntimeError("global event filter was not synced to the URL")
            if "audit.checkpoint.created" not in page.inner_text("body"):
                raise RuntimeError("global event filter removed matching events")
            global_filter.fill("")
            page.wait_for_timeout(250)
            if "global_filter" in page.url:
                raise RuntimeError("cleared global event filter remained in the URL")
            global_type = page.get_by_label("全局事件类型精确过滤")
            global_type.fill("audit.checkpoint.created")
            page.wait_for_timeout(600)
            if "g_event_type=audit.checkpoint.created" not in page.url:
                raise RuntimeError("exact event_type filter was not synced to the URL")
            if "audit.checkpoint.created" not in page.inner_text("body"):
                raise RuntimeError("exact event_type filter returned no matching events")
            with page.expect_download() as dl_info:
                page.get_by_role("button", name="导出全局事件 CSV").click()
            download = dl_info.value
            if download.suggested_filename != "arnoex-audit-events.csv":
                raise RuntimeError(f"unexpected CSV filename: {download.suggested_filename}")
            csv_text = Path(download.path()).read_text(encoding="utf-8")
            if "event_type" not in csv_text.splitlines()[0] or "audit.checkpoint.created" not in csv_text:
                raise RuntimeError("CSV download does not contain filtered events")
            page.reload(wait_until="networkidle")
            page.wait_for_timeout(700)
            page.get_by_role("tab", name="全局事件").click()
            page.wait_for_timeout(400)
            restored_type = page.get_by_label("全局事件类型精确过滤").input_value()
            if restored_type != "audit.checkpoint.created":
                raise RuntimeError(f"exact filter was not restored after reload: {restored_type!r}")
            if "g_event_type=audit.checkpoint.created" not in page.url:
                raise RuntimeError("exact filter URL parameter lost after reload")
            global_type = page.get_by_label("全局事件类型精确过滤")
            global_type.fill("")
            page.wait_for_timeout(500)
            if "g_event_type" in page.url:
                raise RuntimeError("cleared exact event_type filter remained in the URL")
            global_since = page.get_by_label("全局事件起始时间")
            global_since.fill("2030-01-01T00:00")
            page.wait_for_timeout(600)
            if "g_since=2030-01-01T00" not in page.url:
                raise RuntimeError("global time filter was not synced to the URL")
            if "暂无全局事件" not in page.inner_text("body"):
                raise RuntimeError("global time filter did not produce empty state")
            with page.expect_download() as future_csv_info:
                page.get_by_role("button", name="导出全局事件 CSV").click()
            future_csv_download = future_csv_info.value
            future_csv_lines = Path(future_csv_download.path()).read_text(encoding="utf-8").splitlines()
            if len(future_csv_lines) != 1:
                raise RuntimeError(f"future-time CSV should contain header only, got {len(future_csv_lines)} lines")
            page.reload(wait_until="networkidle")
            page.wait_for_timeout(700)
            page.get_by_role("tab", name="全局事件").click()
            page.wait_for_timeout(400)
            restored_since = page.get_by_label("全局事件起始时间").input_value()
            if restored_since != "2030-01-01T00:00":
                raise RuntimeError(f"global time filter was not restored after reload: {restored_since!r}")
            if "暂无全局事件" not in page.inner_text("body"):
                raise RuntimeError("restored future-time filter did not keep empty state")
            global_since = page.get_by_label("全局事件起始时间")
            global_since.fill("")
            page.wait_for_timeout(600)
            if "g_since" in page.url:
                raise RuntimeError("cleared global time filter remained in the URL")
            if "audit.checkpoint.created" not in page.inner_text("body"):
                raise RuntimeError("clearing global time filter did not restore events")
            page.goto(f"{base}/function/tasks/detail?id={task_id}&tab=audit", wait_until="networkidle")
            page.wait_for_timeout(800)
            detail_body = page.inner_text("body")
            if "审计事件" not in detail_body or "链状态" not in detail_body:
                raise RuntimeError("task detail embedded audit tab missing")
            shot = (repo / args.screenshot).resolve()
            shot.parent.mkdir(parents=True, exist_ok=True)
            page.screenshot(path=str(shot), full_page=True)
            browser.close()

        result = {
            "trace_heading": True,
            "task_selected": True,
            "checkpoint_button": True,
            "checkpoint_pagination": True,
            "checkpoint_filter": True,
            "checkpoint_time_filter": True,
            "event_type_filter": True,
            "event_time_filter": True,
            "task_csv_download": True,
            "policy_tab": True,
            "disabled_badge": True,
            "global_events_tab": True,
            "global_filter_sync": True,
            "global_exact_filter": True,
            "csv_download": True,
            "url_filter_restore": True,
            "global_time_filter": True,
            "csv_time_filter": True,
            "global_time_restore": True,
            "embedded_audit_tab": True,
            "console_errors": errors[:5],
            "screenshot": str(Path(args.screenshot)),
        }
        print(json.dumps(result, ensure_ascii=False))
        return 0 if not errors else 1
    finally:
        if proc is not None:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
        shutil.rmtree(tmpdir, ignore_errors=True)


if __name__ == "__main__":
    raise SystemExit(main())
