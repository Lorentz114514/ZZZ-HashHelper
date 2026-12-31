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

## D3dx 角色位

- ZZZSlots 是本项目为 [numlinka/d3dxSkinManage](https://github.com/numlinka/d3dxSkinManage) 编写的独立 GPL-3.0 插件。使用管理器的插件入口、菜单、分类和对象列表接口。包中没有该管理器本体、其他作者的插件、游戏资源或头像。
- 适配参考 [插件加载方式](https://github.com/numlinka/d3dxSkinManage/blob/36eb3fd7bfe7da0894a1e1a51893817006dba7f4/docs/help/tutorial-plugins.md)、[分类参照](https://github.com/numlinka/d3dxSkinManage/blob/36eb3fd7bfe7da0894a1e1a51893817006dba7f4/docs/help/tutorial-classify.md)、[对象列表](https://github.com/numlinka/d3dxSkinManage/blob/384846440ca7c33c2437b62198e4b1d20cac1158/src/module/_mods_manage.py) 及 [get_ZZZ_images 缩略图目录格式](https://github.com/numlinka/d3dxSkinManage/blob/36eb3fd7bfe7da0894a1e1a51893817006dba7f4/docs/resources/plugins/get_ZZZ_images.md)。
- 实装名单的事实核对来自 [BWIKI 角色图鉴](https://wiki.biligame.com/zzz/角色图鉴)、[挽昼](https://wiki.biligame.com/zzz/挽昼)、[知更鸟](https://wiki.biligame.com/zzz/知更鸟)。插件只读取已实装列表的角色名称，并检查总数。内置 3.4 的两个名称和过往名称，用于离线显示及排除旧角色。
- 默认分类参考 [Enka Network 的绝区零数据](https://github.com/EnkaNetwork/API-docs/tree/master/store/zzz) 中的模型标签及简体中文名。模型标签与 D3dx 分类的映射为本项目的约定。程序包未附带该数据库、图鉴页面或图片。
- 工作目录和停用缓存规则参考 numlinka 的 [用户环境定义](https://github.com/numlinka/d3dxSkinManage/blob/384846440ca7c33c2437b62198e4b1d20cac1158/src/core/userenv.py) 与 [模组管理代码](https://github.com/numlinka/d3dxSkinManage/blob/384846440ca7c33c2437b62198e4b1d20cac1158/src/module/_mods_manage.py)。界面截图来自隔离测试目录和模拟 Mod。
