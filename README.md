# ZZZ 哈希助手

Windows 原生桌面工具，适用于绝区零 XXMI、ZZMI 和 3DMigoto Mod。按角色、部件和资源类型预览哈希变化，确认后备份并修复 INI。配套的 ZZZSlots 插件可以在 numlinka 的 D3dx 管理器里自动显示新实装角色。

## 下载与启动

在 [Releases](https://github.com/Lorentz114514/ZZZ-HashHelper/releases) 中下载以 `-Windows-x64.zip` 结尾的完整包，解压到 Mods 目录之外，双击 **ZZZHashHelper.exe**。Windows 10 / 11 x64 下不需要额外安装 Python、Go 或 WebView。完整包已经内置插件。

![Windows 桌面版扫描示例](docs/preview.png)

## D3dx 应该选哪个文件夹

先在 D3dx 登录绝区零用户，启用需要检查的 Mod，等待解压完成。启动助手后核对顶部目录。助手会尝试在本地固定盘根目录的 `ZZZMOD`、`d3dxSkinManage` 和常用安装位置寻找管理器。启动时只读扫描。没有定位成功时，点击「浏览」选择管理器总目录，例如 `E:\ZZZMOD`。也可以直接把目录拖到窗口上。

| 目录 | 用途 |
| --- | --- |
| `home\用户名\work\Mods` | **选这一层**。长编号文件夹中通常有解压后的 Mod 配置。 |
| `resources\mods` | 仓库里是无扩展名的压缩包。选择这里时，助手会查找对应的工作目录。 |
| `work\XXMI\Mods` | 如果这里只有修复工具，助手会优先查找同一用户的 `work\Mods`。 |
| `mod_temp`、`mods_temp` | 临时目录，跳过。 |
| `disabled-…` | 停用的缓存。要检查它，请在管理器里启用对应的 Mod 后重扫。 |

只检测到一个明确的绝区零用户时自动定位。若有多个候选，请双击需要的用户。工作目录只包含管理器实际解压的内容，扫描数量可能远少于仓库文件数。助手不会启动目录里的其他 EXE，不修改仓库原包。清理缓存、重新导入或重新解压后可能需要再次修复。

## 自动加入实装角色

1. 退出 D3dx，在助手中进入「自动角色位」。确认管理器目录，点「安装插件」或「升级插件」。助手会识别原版 v1.1.0，先将旧文件夹移到管理器根目录备份。自定义版本会提示冲突。
2. 重新打开 D3dx，登录绝区零，查看「Mods 管理」的对象栏。插件会显示 **3.4 及之后新实装的角色**，前 62 名角色维持原有显示规则。挽昼默认在「代理人·成女」，知更鸟默认在「代理人·少女」。没有 Mod 时也可以看到 `[0/0]`。
3. 选中角色，拖入 Mod，在导入窗口核对对象名。右键分类 →「查看实装角色…」可查看当前分类和同步状态。安装后可以关闭助手。

![自动角色位安装页面](docs/d3dx-install.png)

![在 numlinka 的分类中显示空位](docs/d3dx-created.png)

![实装角色与所在分类](docs/d3dx-slots.png)

### 数据来源与停用

- 内置挽昼、知更鸟。插件在识别到绝区零用户后每 12 小时检查 [BWIKI 已实装图鉴](https://wiki.biligame.com/zzz/角色图鉴)。仅接受已实装列表，校验总数、已知角色与重名情况。新名称需要分类时，再参考 [Enka 的模型标签](https://github.com/EnkaNetwork/API-docs/tree/master/store/zzz)。缺少分类时优先使用现有「代理人」或「角色」，否则显示在「代理人·新实装」。用户已有精确分类或通配规则优先。
- 用户名中含绝区零、ZZZ、ZZMI，或有「绳匠」「邦布」等可识别分类时启用。图鉴更新可能滞后。网络异常、管理器缺少联网模块或图鉴格式变动时，保留内置名单和当前用户 `ZZZHashHelper\released-v1.json` 的有效缓存。数据请求不包含用户文件或登录凭据。
- 新角色位是管理器运行时的显示和导入分类。插件不自动写入分类文件、索引或启用状态，不下载头像。**实装名单与模型哈希各自更新**，已有角色位不代表有可用的哈希修复。右键菜单保留 v1.1.0 旧记录的撤销入口。
- 如需手动安装，将 `ZZZSlots-1.2.0.zip` 解压到管理器的 `plugins` 下，确保文件位于 `plugins\ZZZSlots\main.py`。请只安装可信插件。停用时退出管理器，把整个 `ZZZSlots` 文件夹移出 `plugins`。实时空位会随之隐藏，缺少原分类参照的已有 Mod 可能回到「未分类」。

## 更新后检查 Mod

1. 关闭游戏和配置编辑器。XXMI 独立用户可直接选择 `XXMI Launcher\ZZMI\Mods` 或单个已解压的 Mod 目录。
2. 可点「同步哈希资料」更新社区库，再点「扫描 Mod」。点击一行查看文件、行号、部件和判断依据。
3. 核对所选项，点击「备份并修复」。筛选保留隐藏行的勾选，可以先点「清空」再逐项选择。修复完成后复扫，并在允许使用 Mod 的环境中检查效果。

## 如何读扫描结果

| 状态 | 含义和处理 |
| --- | --- |
| 可修复 | 旧值能唯一对应到同一角色部件的目标资源，且未发现需要核对的条件。默认勾选，可取消。 |
| 需确认 | 包括贴图规格、索引变化、共用目标、跨文件冲突、名称推测和用户提供的候选值。默认不选，展开核对后逐项勾选。 |
| 已拦截 | 同一旧值有多个目标、同一文件出现合并冲突、配置语法异常或分组无法对齐。保留原文。 |
| 已匹配 | 所选资料中仍存在此值。仅表示当前依据能对上，不能保证在游戏里显示正常。 |
| 未收录 | 所选来源缺少依据，或这个范围内不包含该角色。可换用其他来源。 |

「角色库」页面支持按中英文名和历史哈希查询，双击记录可以复制当前哈希。「导出报告」保存 JSON，包括扫描行、相对文件名和所选行号。报告可能暴露你安装的 Mod 名称，分享前请自行检查。

## 选择修复依据

### 角色库

本版整理了 [ZZMI 社区资料库](https://github.com/leotorrez/ZZ-Model-Importer-Assets) 截至 [2026-09-20 的记录](https://github.com/leotorrez/ZZ-Model-Importer-Assets/commit/e1673e89930025fdba89a687540bd5b944eb8b5f)，包括 92 份角色或服装资料、193 个资料版本、2,712 个不同的历史哈希。日期指仓库提交日期。同一角色的不同服装可算作多份资料。

默认离线使用内置资料或上次同步的缓存。手动同步会核对公开仓库主线，获取有变化的 `PlayerCharacterData/*/hash.json`，检查文件长度和 Git 文件编号，合并到当前历史。只保存本机实际同步到的后续快照，跳过的中间版本可能缺失。GitHub 连接失败、限流或数据异常时保留旧库。同步失败后可以直接用离线数据扫描。

### 本地对照

已有新版角色资料时，选择「本地新旧对照」，点「扫描 Mod」，按提示选择资料文件夹。不选择旧版即使用内置或已同步的历史。也可同时选择两份旧版和新版目录，目录内的角色名应相同，如 `old\Anby\hash.json` 与 `new\Anby\hash.json`。仅在这次扫描使用，不覆盖全局角色库。

配套的 `supplement` 是 **可选** 的独立补充包，采用 [2026-11-05 的社区分支快照](https://github.com/Satan1c/ZZ-Model-Importer-Assets/tree/52ed5f319b35cc5ffc67b3d102ac9e5b064947cd/PlayerCharacterData)。其中有 `SunnaKfc`、`Roxy`、`Phoenix`、`PhoenixDaydream`、`PhoenixIllness` 共五份资料。需要时跳过旧版，再选它作新版资料。新增角色只有一份记录时，可能只够识别已有资源，无法推断之前所有旧值。若主库已有更近的相应记录，请避免用旧快照覆盖。

### 参考 Mod

大版本刚更新、没有新资料时，如果你有同一角色、同一服装且已经可以使用的 Mod，可把它单独解压到待修复目录外，在这里选作参考。两边文件夹不能重叠。

程序只读参考 INI 中可识别的标准缓冲区段，按资源归属匹配。库中未见的目标值，须有同一参考文件内、同角色同部件的另一条已知哈希佐证。存在多种目标、旧值仍在参考包中、索引条件不一致或疑似回退时会拦截。这里不导入贴图、模型、命令和索引条件。参考结果始终需要手工确认，程序无法自行验证这个参考 Mod 是否适合你的游戏版本。

### 帧分析

已有单次 `FrameAnalysis-...` 导出时，选择包含 `000057-ib=...`、`000057-vb1=...` 等文件的目录。程序只看文件名，按帧号、上下文和绘制编号分组。至少两个独立且位置正确的已知值须指向唯一部件。支持 IB、VB1（Texcoord）、VB2（Blend）候选。VB0 只参与佐证。涉及旧值共存、多种候选、已改写标记或矛盾信息时会跳过或拦截。

这个功能仅适用于受支持的文件名格式，建议使用原始资源记录。推测结果需要逐项核对，已有索引条件保持原样。它无法从一个旧哈希单独算出新值，也不会启动游戏或生成帧分析文件。

### 手动映射

选择「手动 CSV 对照表」后点「扫描 Mod」，导入 UTF-8 CSV。表头可省略，角色和部件可留空。示例取自内置历史。

```csv
old,new,agent,part
39538886,496a781d,Anby,Hair
4f4a54f0,ed9cb852,Ellen,Body
```

仅旧哈希用作匹配键，角色和部件是备注。尽量只选择目标 Mod 文件夹。使用英文逗号，每个旧值只能出现一次。链式、循环、全零和相等的值会被拒绝。手动映射不改索引条件，须逐项确认。

## 备份、恢复与限制

- 扫描只读。写入前会重新校验文件，先把整批原件保存到扫描根目录的 `DISABLED_ZZZHashBackups`。D3dx 的 `work\Mods` 下改用 `_ZZZHashBackups`，以避开管理器的停用缓存清理。备份按批次编号分组，校验成功后才使用临时文件替换。发生写入错误会尝试回退整批。中断后请先检查「备份恢复」中是否有待恢复批次。
- 恢复时选择**修复时的同一个扫描目录**。例如原来选择单个 Mod 文件夹，就要回到那个文件夹。多次修改同一文件时请从最新批次开始。恢复会核对备份、记录以及当前文件。后续有手工改动、文件被移动或备份不完整时会停止，避免抹掉用户的新内容。
- `manifest.json` 的 `entries` 顺序对应 `000001.bak`、`000002.bak` 等原件。请保留备份目录，并另存重要 Mod。备份仅包含此次更改的 INI。写入过程中请勿强制结束进程或同时运行其他修复器。
- 仅处理 `[TextureOverride...]` 里的非零 8 位十六进制 `hash`，保留字节编码、注释、换行和未修改的命令。支持 UTF-8、GBK 等兼容 ASCII 的编码和带 BOM 的 UTF-16。部分旧编码段名在界面里可能显示为替代字符，文件原文保留。
- 使用角色资料时，对能唯一对齐同名分组的 IB 可联动变更原有 `match_first_index`、`match_index_count`。此类更改需要展开核对。程序不会补写原来没有的条件。
- 跳过停用目录、常见备份、链接、部分系统配置、`d3dx.ini`、着色器覆盖段和非字面量。不递归解释 `d3dx.ini` 里的加载规则。扫描上限为单个 INI 16 MiB、累计 256 MiB、20,000 个 INI、100,000 条记录。大型集合可分目录扫描。
- 哈希修复只处理本地配置，不读写游戏进程，不安装或替换 DLL。若骨骼权重、模型拓扑、缓冲区格式、着色器或 Mod 脚本发生变化，单改哈希可能仍无法恢复，需要作者更新。请遵守游戏规则。[ZZMI 项目说明](https://github.com/leotorrez/ZZ-Model-Importer) 提醒在官方服务器使用 Mod 存在账号风险。

## 示例与命令行

「只读示例」不访问你的 Mod 目录。若要实际试写，可以先复制 `examples\Mods` 到临时目录，选择该副本。内置库对样例的初始结果为 3 项可修复、1 项需确认、1 项已匹配、1 项未收录。`examples\Reference` 可用于测试安比的「参考 Mod」。`examples\LocalMods`、`examples\old` 和 `examples\new` 是独立的虚构数据，只用于测试本地对照。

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

Windows 版使用 Win32 桌面控件，不启动本地 HTTP 服务。只有主动同步哈希时，助手才向 GitHub 请求公开元数据。哈希缓存位于 `%APPDATA%\ZZZHashHelper\catalog-v1.json`。D3dx 插件独立检查公开实装名单。EXE 未签名。

源码随 Windows 包一同提供，也可以下载 GitHub 发行页的 Source code。使用 Go 1.25 或更高版本，运行时仅依赖标准库。下面是 Windows x64 的 PowerShell 构建步骤。已有内置资料可直接构建，不需要下载外部模型仓库。

```powershell
go test ./...
go vet ./...
$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"
go build -trimpath -buildvcs=false -ldflags="-s -w -buildid= -H=windowsgui" -o ZZZHashHelper.exe .
```

复现发行版的图标、应用清单和版本信息，需要在上面 `go build` 之前运行以下两行。发行版使用 Go 1.27.5。

```powershell
go install github.com/tc-hib/go-winres@v0.3.3
& "$(go env GOPATH)\bin\go-winres.exe" make --arch amd64
```

`tools/catalog.py` 可从本地上游 Git 历史按固定提交重新生成 `data/history.json`。非 Windows 源码保留原有本地界面和 `tools/test_ui.py` 测试，Windows 版不会编入这些网页。设置 `ZZHASH_TEST_LIVE=1` 后，`go test -run TestLiveRepository -count=1` 会额外核对公开仓库。默认测试不需要互联网。Windows 交互测试环境可设置 `ZZHASH_TEST_DIALOG=1` 单独测试文件夹选择和取消。

插件离线测试可运行 `python -m unittest tools.test_slots`。集成测试使用 `python tools/test_d3dx_host.py 上游源码目录`，目录下应包含 `module/_mods_manage.py`，需要 Tk、ttkbootstrap 1.10.1、Pillow、pyperclip 和图形环境。已用 numlinka 1.5.38 和 1.6.4 的原版组件、临时用户和模拟 Mod 测试。Windows EXE 在 Wine 下验证，未在完整原生 Windows 游戏环境测试。

本工具为独立社区项目。许可证见 [LICENSE](LICENSE)，来源、处理方式和第三方许可见 [THIRD_PARTY.md](THIRD_PARTY.md)。
