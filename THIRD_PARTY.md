# 来源与许可

ZZZ 哈希助手为独立的社区工具，与米哈游、HoYoverse、XXMI 及 ZZMI 项目没有隶属或背书关系。项目以 GNU GPL 第 3 版分发，完整条款见 [LICENSE](LICENSE)。不提供担保。软件包附带同版本源代码和构建方法。

## 角色元数据

- 来源为 [leotorrez/ZZ-Model-Importer-Assets](https://github.com/leotorrez/ZZ-Model-Importer-Assets) 及其贡献者，依[仓库的 GPL-3.0 许可](https://github.com/leotorrez/ZZ-Model-Importer-Assets/blob/e1673e89930025fdba89a687540bd5b944eb8b5f/LICENSE) 使用。
- 2026-12-30 整理了截止到 [e1673e8](https://github.com/leotorrez/ZZ-Model-Importer-Assets/commit/e1673e89930025fdba89a687540bd5b944eb8b5f) 的主线历史。仅选取 `PlayerCharacterData/*/hash.json`，按角色目录去重未更改的版本，增加提交编号、提交日期和 Git 文件编号，重新排版为 `data/history.json`。整理脚本为 `tools/catalog.py`。没有打包模型、游戏贴图、音频、外部可执行文件或游戏代码。
- 角色中文名可参考[角色介绍](https://zenless.hoyoverse.com/zh-cn/character)。服装标注用于区分目录，匹配以原始资料目录名为准。
- 功能设计参考 [ZZMI 说明](https://github.com/leotorrez/ZZ-Model-Importer)、[ZZMI 的 d3dx.ini](https://github.com/leotorrez/ZZMI-Package/blob/b82cef352fb8cb62aef868a9bce5d901446a3a09/ZZMI/d3dx.ini) 和 [XXMI Tools 的 ZZZ 导出模板](https://github.com/leotorrez/XXMITools/blob/45be554727cb3c79f07cffa810d60073c19f4b3d/templates/Zenless%20Zone%20Zero.ini.j2)。

## 运行库

程序使用 Go 标准库。Go Authors 的许可见 [licenses/Go.txt](licenses/Go.txt)。界面使用系统字体和自行绘制的 SVG 图形，无远程依赖。

## 附加资料与构建工具

- `supplement/PlayerCharacterData` 的 `SunnaKfc`、`Roxy`、`Phoenix`、`PhoenixDaydream`、`PhoenixIllness` 五份 `hash.json` 来自 [Satan1c/ZZ-Model-Importer-Assets 的 52ed5f3 快照](https://github.com/Satan1c/ZZ-Model-Importer-Assets/tree/52ed5f319b35cc5ffc67b3d102ac9e5b064947cd/PlayerCharacterData) 及其贡献者。这个社区分支的快照日期为 2026-11-05，按[仓库 GPL-3.0 许可](https://github.com/Satan1c/ZZ-Model-Importer-Assets/blob/52ed5f319b35cc5ffc67b3d102ac9e5b064947cd/LICENSE) 原样附带。程序不自动合并这些数据，也不会联网更新此分支。
- 帧分析文件名规则参考 [3Dmigoto 的 FrameAnalysis.cpp](https://github.com/bo3b/3Dmigoto/blob/master/DirectX11/FrameAnalysis.cpp)。程序仅识别部分导出命名规则，没有嵌入 3Dmigoto 代码。
- `examples/Mods`、`examples/Reference` 和 `examples/rules.csv` 使用上述公开资料中的资源编号编写最小示例。`examples/LocalMods` 及其两份配套资料使用虚构的值。
- Windows 可执行文件的资源由 [go-winres v0.3.3](https://github.com/tc-hib/go-winres/tree/v0.3.3) 生成。构建工具及测试用的 Python、Playwright、Chromium、Wine 均不随程序分发。
