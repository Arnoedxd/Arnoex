# Changelog

## Arnoex v0.1

### v0.1

- 完成 ARNOEX 二开版本配置与界面整理。
- 禁用原版 ARTEX 自动更新集成，移除更新 API 路由、更新卡片和顶栏更新提示。
- 生产启动路径不再执行历史 selfupdate Bootstrap 换装/回滚逻辑。
- 兼容旧 `artex_token` 与旧偏好 key，保留历史数据库和运行数据兼容标识。
- 增加顾问模型独立配置与通用/防御性模板。
- 增加任务主 Agent、态势研判 planner、Worker 三角色独立 LLM 配置。
- 增加 CYB 联动配置、CyberStrikeAI MCP 工具目录与直接控制台。
- 增加运行统计、审计脱敏、任务工作目录与进程树隔离加固。

### 上游来源

ARNOEX 基于 ARTEX 开源项目进行二次开发。历史 ARTEX 版本记录与原始许可证归属保留在上游项目及 LICENSE/NOTICE 中。
