# IDA 启动脚本：自动拉起 MCP 插件的 RPC 服务（等价于按 Ctrl+Alt+M）
# 用法: ida.exe -A -S"start_mcp.py" <target>
import traceback
import importlib.util
import os

PLUGIN = os.path.expandvars(r"%APPDATA%\Hex-Rays\IDA Pro\plugins\mcp-plugin.py")


def start():
    try:
        spec = importlib.util.spec_from_file_location("mcp_plugin_autostart", PLUGIN)
        mod = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(mod)
        srv = mod.Server()
        srv.start()
        print("[mcp-script] RPC server start requested OK (port %s)" % mod.Server.PORT)
    except Exception:
        print("[mcp-script] FAILED:\n" + traceback.format_exc())


start()
