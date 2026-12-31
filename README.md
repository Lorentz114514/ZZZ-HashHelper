# ZZZ 哈希助手

一款用于绝区零 XXMI / ZZMI / 3DMigoto Mod 的本地 INI 编辑工具。它按角色、服装、部件和资源类型识别旧哈希，列出差异，按你的选择批量写入，并保留可恢复的原件。

## 下载 Windows 版

打开仓库的 **Releases** 页面，在最新版本的 **Assets** 中下载文件名以 `-Windows-x64.zip` 结尾的压缩包。绿色 **Code → Download ZIP** 和发行页的 **Source code** 提供源码。

Windows 10 / 11 x64 解压即可运行。直接双击 `ZZZHashHelper.exe`，或把单个 Mod 文件夹、`Mods` 目录、`d3dx.ini` 拖到图标上。运行时不需要 Python、Go、管理员权限或浏览器扩展。

![ZZZ 哈希助手的只读示例，展示角色识别、哈希对照和索引条件变更](docs/preview.png)

## 在 D3dx 里新建角色位

v1.1.0 起支持 **numlinka / d3dxSkinManage**。可在「Mods 管理」里提前建好新角色的空对象，选中它再拖入 Mod。这个功能管理本地分类和对象，不会在游戏内创建可操作角色。

### 安装一次

1. 在 D3dx 至少登录过一次绝区零用户，然后退出 D3dx。
2. 打开哈希助手的「D3dx 角色位」，选择包含 `d3dxSkinManage.exe` 的目录并点「检测管理器」。也可以把该 EXE 拖到 `ZZZHashHelper.exe` 图标上。助手会从指定位置、常见安装路径或 `home\用户\work\Mods` 向上查找管理器，未识别时请手选目录。检测依据是目录结构，不能保证同名第三方分支兼容。
3. 确认目录和用户后点「安装插件」。它只写入 `plugins\ZZZSlots`，不会执行管理器或覆盖已有的其他版本。安装好后不需要保持哈希助手开启。

<details>
<summary>查看助手里的管理器检测和安装界面</summary>

![D3dx 角色位安装页](docs/d3dx-install.png)

</details>

**也可单独安装插件。** 将发行页的 `ZZZSlots-1.1.0.zip` 解压到管理器的 `plugins` 下，最终路径应是 `plugins\ZZZSlots\main.py`，中间不要多套一层。已有同名目录时先关掉 D3dx，把旧文件夹移到 `plugins` 外备份。只改文件夹名仍可能被当作插件加载。仅安装可信的 Python 插件。

### 每次版本更新

1. 登录绝区零用户，进入「Mods 管理」。右键左侧已有分类，例如「代理人·成女」，选择「新建角色位…」。也可以选中分类，在中间「对象」栏右键。没有所需分类时先用原版的「添加新的分类」创建。
2. 搜索中英文名，双击加入清单，或按住 Ctrl 多选再点「加入清单」。也可直接输入新角色名，每行一个。已有参照但没显示的对象可以直接显示。插件按当前用户和分类处理，候选没有自动指定体型、性别或服装分类，请核对你选中的分类。
3. 确认后新角色出现在中间「对象」栏，默认选中本批第一项。没有 Mod 时显示 `[0/0]`，仓库有记录时总数可能大于零。选中目标角色后，像平时一样拖入 Mod，核对导入对话框的对象名。助手不创建占位 Mod，不修改启用状态或资源索引。

![在管理器内多选或输入角色](docs/d3dx-slots.png)

![测试环境里的空对象及原有对象](docs/d3dx-created.png)

### 自动识别与撤销

- 插件内置 63 个角色名，排除已知换装目录。还会查看本用户的分类参照、本地 `thumbnail\头像` 文件名、常用的 `_redirection.ini` 共享头像指向和哈希助手已有的同步缓存。大版本后可以先在助手里点「同步资料」，再打开建位对话框。候选日期为资料记录日期。未知目录可能是服装或英文代号，加入后可以直接改成你希望的名字。
- 只读取本地资料，不会联网下载头像。D3dx 仍负责按其现有缩略图配置显示图标。没有同名头像时也可以建位。插件不向哈希库写入虚构哈希，不需要先知道角色哈希。
- 按名称去重。其他分类的精确名称或通配规则命中时停止该批操作。保存前会复查当前登录用户、分类文件和原始内容。新名称追加到 `home\用户\classification\分类名`，空位记录和原文件备份留在该用户的 `ZZZHashHelper` 目录。
- 右键原分类，点「撤销上次建位」可撤销该分类最近一批。若新增角色已导入本地 Mod，或分类文件后来被编辑，会保留当前数据并拒绝撤销。若需手动核对，分类记录 JSON 的 `category` 是分类名，`last.checksum` 对应同目录下以该值命名的 `.bak`。遇到断电留下 `writing.lock` 时，先退出程序、备份并核对数据，确认无人写入后再移除该锁文件。
- 插件通过原生入口加载，在运行时扩展管理器返回的对象列表，仅额外显示被创建且仍有对应分类参照的空位。停用时先退出 D3dx，再将 `plugins\ZZZSlots` 移出插件目录。原有分类参照保留，空位将按管理器默认规则隐藏。要撤销分类变更，请先在插件内操作。
- 测试使用 numlinka 1.5.38 和 1.6.4 的原版加载器、菜单、分类、索引、Tk 列表及导入表单逻辑，配合临时用户和模拟 Mod。未在用户电脑的完整 Windows 管理器中实测。其他分支如果没有兼容的插件入口，不能保证使用。源代码测试命令为 `python -m unittest tools.test_slots`。可在有图形环境、Tk 8.6、ttkbootstrap 1.10.1、Pillow 和 pyperclip 的独立环境中运行 `python tools/test_d3dx_host.py 上游源码目录`，该目录应直接包含 `module/_mods_manage.py`。

## 大版本更新后怎么用

1. **把工具解压到 Mods 目录外。** 包内含用于测试的 INI。双击程序后保持控制台开启。如果浏览器没有打开，复制窗口里的完整临时地址到 Edge 或 Chrome。首次可点「查看只读示例」。
2. **选目录。** 关闭游戏和配置编辑器，选择 `XXMI Launcher\ZZMI\Mods` 或一个已经解压的 Mod 目录。程序会尝试查找常见的 ZZMI 位置。可以直接粘贴路径。自定义 `include_recursive` 时，请手动选择实际加载的目录。
3. **同步并扫描。** 首选「角色库」。可选「同步资料」，或勾选「扫描前联网同步」。点击「扫描 Mod」只做预览。仓库更新有时会落后于游戏，请看清界面右上角的日期。
4. **核对并写入。** 点击记录展开段名、文件、行号和判断依据。输入角色名、哈希或文件名可以筛选。筛选保留其他行的勾选状态，只处理一个角色时点击「只选筛选内可修复项」，也可以先清空再选择。点击「备份并修复」，核对数量和路径后确认。
5. **验证。** 使用同一数据来源复扫，再在允许使用 Mod 的环境中检查效果。完成后点右上角退出。仅关闭浏览器时，普通启动的程序会在失去心跳约 4 分钟后退出。

## 如何读扫描结果

| 状态 | 含义和处理 |
| --- | --- |
| 可修复 | 旧值能唯一对应到同一角色部件的目标资源，且未发现需要核对的条件。默认勾选，可取消。 |
| 需确认 | 包括贴图规格、索引变化、共用目标、跨文件冲突、名称推测和用户提供的候选值。默认不选，展开核对后逐项勾选。 |
| 已拦截 | 同一旧值有多个目标、同一文件出现合并冲突、配置语法异常或分组无法对齐。保留原文。 |
| 已匹配 | 所选资料中仍存在此值。仅表示当前依据能对上，不能保证在游戏里显示正常。 |
| 未收录 | 所选来源缺少依据，或这个范围内不包含该角色。可换用其他来源。 |

「角色库」页面支持按中英文名和历史哈希查询，点击哈希可以复制。「导出报告」保存 JSON，包括扫描行、相对文件名和所选行号。报告可能暴露你安装的 Mod 名称，分享前请自行检查。

## 选择修复依据

### 角色库

本版整理了 [ZZMI 社区资料库](https://github.com/leotorrez/ZZ-Model-Importer-Assets) 截至 [2026-09-20 的记录](https://github.com/leotorrez/ZZ-Model-Importer-Assets/commit/e1673e89930025fdba89a687540bd5b944eb8b5f)，包括 92 份角色或服装资料、193 个资料版本、2,712 个不同的历史哈希。日期指仓库提交日期。同一角色的不同服装可算作多份资料。

默认离线使用内置资料或上次同步的缓存。手动同步会核对公开仓库主线，获取有变化的 `PlayerCharacterData/*/hash.json`，检查文件长度和 Git 文件编号，合并到当前历史。只保存本机实际同步到的后续快照，跳过的中间版本可能缺失。GitHub 连接失败、限流或数据异常时保留旧库。若勾选扫描前联网同步，失败时会中止该次扫描，取消勾选即可用离线数据重试。

### 本地对照

已有新版角色资料时，把「新版资料」设为 `PlayerCharacterData`、其父目录、角色目录或粘贴 `角色名\hash.json`。旧版留空即使用内置或同步的历史。也可同时选择两份旧版和新版目录，目录内的角色名应相同，如 `old\Anby\hash.json` 与 `new\Anby\hash.json`。仅在这次扫描使用，不覆盖全局角色库。

配套的 `supplement` 是 **可选** 的独立补充包，采用 [2026-11-05 的社区分支快照](https://github.com/Satan1c/ZZ-Model-Importer-Assets/tree/52ed5f319b35cc5ffc67b3d102ac9e5b064947cd/PlayerCharacterData)。其中有 `SunnaKfc`、`Roxy`、`Phoenix`、`PhoenixDaydream`、`PhoenixIllness` 共五份资料。需要时选它作「新版资料」，旧版留空。新增角色只有一份记录时，可能只够识别已有资源，无法推断之前所有旧值。若主库已有更近的相应记录，请避免用旧快照覆盖。

### 参考 Mod

大版本刚更新、没有新资料时，如果你有同一角色、同一服装且已经可以使用的 Mod，可把它单独解压到待修复目录外，在这里选作参考。两边文件夹不能重叠。

程序只读参考 INI 中可识别的标准缓冲区段，按资源归属匹配。库中未见的目标值，须有同一参考文件内、同角色同部件的另一条已知哈希佐证。存在多种目标、旧值仍在参考包中、索引条件不一致或疑似回退时会拦截。这里不导入贴图、模型、命令和索引条件。参考结果始终需要手工确认，程序无法自行验证这个参考 Mod 是否适合你的游戏版本。

### 帧分析

已有单次 `FrameAnalysis-...` 导出时，选择包含 `000057-ib=...`、`000057-vb1=...` 等文件的目录。程序只看文件名，按帧号、上下文和绘制编号分组。至少两个独立且位置正确的已知值须指向唯一部件。支持 IB、VB1（Texcoord）、VB2（Blend）候选。VB0 只参与佐证。涉及旧值共存、多种候选、已改写标记或矛盾信息时会跳过或拦截。

这个功能仅适用于受支持的文件名格式，建议使用原始资源记录。推测结果需要逐项核对，已有索引条件保持原样。它无法从一个旧哈希单独算出新值，也不会启动游戏或生成帧分析文件。

### 手动映射

可粘贴或导入 UTF-8 CSV。表头可省略，角色和部件可留空。示例取自内置历史。

```csv
old,new,agent,part
39538886,496a781d,Anby,Hair
4f4a54f0,ed9cb852,Ellen,Body
```

仅旧哈希用作匹配键，角色和部件是备注。尽量只选择目标 Mod 文件夹。使用英文逗号，每个旧值只能出现一次。链式、循环、全零和相等的值会被拒绝。手动映射不改索引条件，须逐项确认。

## 备份、恢复与限制

- 扫描只读。写入前会重新校验文件，先把整批原件保存到扫描根目录的 `DISABLED_ZZZHashBackups\批次编号`，校验成功后才使用临时文件替换。发生写入错误会尝试回退整批。中断后请先检查「备份恢复」中是否有待恢复批次。
- 恢复时选择**修复时的同一个扫描目录**。例如原来选择单个 Mod 文件夹，就要回到那个文件夹。多次修改同一文件时请从最新批次开始。恢复会核对备份、记录以及当前文件。后续有手工改动、文件被移动或备份不完整时会停止，避免抹掉用户的新内容。
- `manifest.json` 的 `entries` 顺序对应 `000001.bak`、`000002.bak` 等原件。请保留备份目录，并另存重要 Mod。备份仅包含此次更改的 INI。写入过程中请勿强制结束进程或同时运行其他修复器。
- 仅处理 `[TextureOverride...]` 里的非零 8 位十六进制 `hash`，保留字节编码、注释、换行和未修改的命令。支持 UTF-8、GBK 等兼容 ASCII 的编码和带 BOM 的 UTF-16。部分旧编码段名在界面里可能显示为替代字符，文件原文保留。
- 使用角色资料时，对能唯一对齐同名分组的 IB 可联动变更原有 `match_first_index`、`match_index_count`。此类更改需要展开核对。程序不会补写原来没有的条件。
- 跳过停用目录、常见备份、链接、部分系统配置、`d3dx.ini`、着色器覆盖段和非字面量。不递归解释 `d3dx.ini` 里的加载规则。扫描上限为单个 INI 16 MiB、累计 256 MiB、20,000 个 INI、100,000 条记录。大型集合可分目录扫描。
- 哈希修复只处理本地配置，不读写游戏进程，不安装或替换 DLL。若骨骼权重、模型拓扑、缓冲区格式、着色器或 Mod 脚本发生变化，单改哈希可能仍无法恢复，需要作者更新。请遵守游戏规则。[ZZMI 项目说明](https://github.com/leotorrez/ZZ-Model-Importer) 提醒在官方服务器使用 Mod 存在账号风险。

## 示例与命令行

「查看只读示例」不访问你的 Mod 目录。若要实际试写，可以先复制 `examples\Mods` 到临时目录，选择该副本。内置库对样例的初始结果为 3 项可修复、1 项需确认、1 项已匹配、1 项未收录。`examples\Reference` 可用于测试安比的「参考 Mod」。`examples\LocalMods`、`examples\old` 和 `examples\new` 是独立的虚构数据，只用于测试本地对照。

PowerShell 中可以按需运行以下命令。只有 `scan -apply` 和 `restore` 会改动 Mod 文件。`scan -sync -apply` 适合希望在更新后一次完成同步、扫描和修复的用户。请先用不带 `-apply` 的命令查看结果。

```powershell
.\ZZZHashHelper.exe info
.\ZZZHashHelper.exe demo
.\ZZZHashHelper.exe scan -mods "D:\XXMI\ZZMI\Mods" -sync
.\ZZZHashHelper.exe scan -mods "D:\XXMI\ZZMI\Mods" -sync -apply
.\ZZZHashHelper.exe history -mods "D:\XXMI\ZZMI\Mods"
.\ZZZHashHelper.exe restore -mods "D:\XXMI\ZZMI\Mods" -id "替换为实际备份编号"
```

```powershell
.\ZZZHashHelper.exe scan -mods ".\examples\LocalMods" -old ".\examples\old" -new ".\examples\new" -json
.\ZZZHashHelper.exe scan -mods ".\examples\Mods" -ref ".\examples\Reference"
.\ZZZHashHelper.exe scan -mods ".\examples\Mods" -rules ".\examples\rules.csv"
.\ZZZHashHelper.exe scan -mods "D:\XXMI\ZZMI\Mods" -frame "D:\Captures\FrameAnalysis-日期"
```

命令行 `-apply` 只写入「可修复」项目。`-ref`、`-frame` 和 `-rules` 只能在界面确认写入。命令行 `-json` 的扫描输出会包含扫描根路径，注意隐私。`sync` 单独更新资料，`help` 查看全部参数。

## 本机运行与构建

界面只监听本机 `127.0.0.1` 的临时端口，每次启动有独立会话。只有主动同步时才向 GitHub 请求公开元数据，不上传你的目录、配置、哈希或帧文件。缓存位于 `%APPDATA%\ZZZHashHelper\catalog-v1.json`。清除此文件即可回到内置资料。启动链接仅供本机使用。发布的 EXE 未做商业代码签名。

源码随 Windows 包一同提供，也可以下载 GitHub 发行页的 Source code。使用 Go 1.25 或更高版本，运行时仅依赖标准库。下面是 Windows x64 的 PowerShell 构建步骤。已有内置资料可直接构建，不需要下载外部模型仓库。

```powershell
go test ./...
go vet ./...
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o ZZZHashHelper.exe .
```

复现发行版的图标、应用清单和版本信息，需要在上面 `go build` 之前运行以下两行。发行版使用 Go 1.27.5。

```powershell
go install github.com/tc-hib/go-winres@v0.3.3
& "$(go env GOPATH)\bin\go-winres.exe" make --arch amd64
```

`tools/catalog.py` 可从本地上游 Git 历史按固定提交重新生成 `data/history.json`。`tools/test_ui.py` 是可选的浏览器端到端测试，需 Python、Playwright 和 Chromium。设置 `ZZHASH_TEST_LIVE=1` 后，`go test -run TestLiveRepository -count=1` 会额外核对公开仓库。默认测试不需要互联网。Windows 交互测试环境可设置 `ZZHASH_TEST_DIALOG=1` 单独测试文件夹选择和取消。

本工具为独立社区项目。许可证见 [LICENSE](LICENSE)，来源、处理方式和第三方许可见 [THIRD_PARTY.md](THIRD_PARTY.md)。
