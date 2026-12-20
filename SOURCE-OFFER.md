# AGPL-3.0 网络服务源码提供说明

ARNOEX 以 GNU Affero General Public License v3.0（AGPL-3.0）发布。除分发二进制时附带源码/许可证外，AGPL-3.0 第 13 条还要求：如果你修改了本项目，并把它作为网络服务提供给远程用户使用，必须向这些用户提供显著、免费、可获取的对应完整源码。

## 运营者需要做什么

1. 确定实际运行的服务版本及其对应源码（包括你对 ARNOEX 的所有修改），优先使用不可变的 commit SHA 或受保护的版本 tag 固定地址。
2. 在用户容易看到的界面、页脚、关于页面或服务说明中放置“源代码”链接；不能只在仓库 README 里说明。
3. 链接应指向**实际运行版本**对应的完整源码，而不是仅指向与本服务无关的上游分支。
4. 如果修改尚未公开，请发布修改后的对应源码，并保持该源码在服务提供期间可访问。
5. 同时保留根目录 `LICENSE`、`NOTICE`、`THIRD_PARTY_NOTICES/` 和适用的第三方声明；不要移除版权与许可证文本。

## 推荐展示文本（固定版本）

```html
<a href="https://github.com/Arnoedxd/Arnoex/tree/v1.2.0">源代码（AGPL-3.0，v1.2.0）</a>
```

上面的 `v1.2.0` 是示例；部署时应替换为实际运行的版本 tag 或 commit SHA：

```text
https://github.com/Arnoedxd/Arnoex/tree/<RELEASE_TAG_OR_COMMIT_SHA>
```

对应源码快照：`https://github.com/Arnoedxd/Arnoex/tree/d73a6943a68ba8e96d46a671b0038e50c69eaaac`（v1.2.0 当前发布快照）。如果实际部署运行的是修改版，请将地址替换为修改版对应源码的固定 tag 或 commit，并在仓库或发布页中保留构建说明；不要只写不带版本的仓库首页。

## 不应误用

- 只把 `LICENSE` 放进二进制，不等于向网络用户提供对应源码；
- 公开的 GitHub 仓库不自动覆盖私有修改或未公开的部署版本；
- 采购/商业合同不能替代 AGPL 对远程用户承担的源码提供义务。

本文件是部署侧的工程说明，不改变仓库根目录 `LICENSE` 的完整条款。
