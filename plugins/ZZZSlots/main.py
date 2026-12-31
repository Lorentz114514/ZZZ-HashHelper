"""ZZZSlots for numlinka/d3dxSkinManage. GPL-3.0-only.

The live roster is a view over the original manager. Automatic slots don't
write classifications or indexes. Keep the v1.1 pin and undo file formats.
"""
import fnmatch
import hashlib
import json
import os
import re
import stat
import threading
import time
import tkinter as tk
from tkinter import ttk, messagebox

__version__ = "1.2.0"
TITLE = "绝区零 · 角色位"
STATE = "ZZZHashHelper"
MAX = 1024 * 1024
join = os.path.join
_cache = {}


def digest(data):
    return hashlib.sha256(data).hexdigest()


def plain(path, directory=False):
    attr = os.lstat(path)
    expected = stat.S_ISDIR if directory else stat.S_ISREG
    if not expected(attr.st_mode) or getattr(attr, "st_file_attributes", 0) & 1024:
        raise ValueError("请使用本地普通目录及文件，已跳过链接或重定向路径")
    return attr


def read_bytes(path, limit=MAX):
    plain(path)
    with open(path, "rb") as stream:
        data = stream.read(limit + 1)
    if len(data) > limit:
        raise ValueError("文件过大，已停止读取")
    return data


def replace(path, old, new):
    """Atomic replacement with a final byte comparison against the preview."""
    temp = join(os.path.dirname(path), ".zzz-" + os.urandom(12).hex() + ".tmp")
    with open(temp, "xb") as stream:
        try:
            stream.write(new)
            stream.flush()
            os.fsync(stream.fileno())
        except Exception:
            stream.close()
            os.unlink(temp)
            raise
    try:
        if old is None:
            if os.path.lexists(path):
                raise ValueError("文件已存在，请重新打开窗口")
        elif read_bytes(path, MAX * 8) != old:
            raise ValueError("文件在操作期间发生变化，请重新打开窗口")
        os.replace(temp, path)
    finally:
        if os.path.lexists(temp):
            os.unlink(temp)


def valid(name):
    # The host uses fnmatch for references and Tk tree item IDs for names.
    return (isinstance(name, str) and name == name.strip() and 0 < len(name) <= 80
            and name not in (".", "..", "--X--", "未分类")
            and not name.endswith(".") and name.isprintable()
            and not any(ch in name for ch in '<>:/\\|?*[]"{}'))


def references(data):
    return [x.strip() for x in data.decode("utf-8").splitlines() if x.strip()]


def extend(before, added):
    if not added:
        return before
    nl = b"\r\n" if b"\r\n" in before or not before else b"\n"
    sep = b"" if not before or before.endswith((b"\n", b"\r")) else nl
    updated = before + sep + nl.join(x.encode("utf-8") for x in added) + nl
    if len(updated) > MAX:
        raise ValueError("分类文件将超过 1 MiB，请缩小范围")
    return updated


def profile():
    import core
    folder = getattr(getattr(core.userenv, "directory", None), "classification", None)
    if not isinstance(folder, (str, os.PathLike)) or not folder:
        raise ValueError("请先登录绝区零用户环境")
    folder = os.path.abspath(folder)
    if os.path.basename(folder).lower() != "classification":
        raise ValueError("无法识别当前用户的分类目录")
    plain(folder, True)
    plain(os.path.dirname(folder), True)
    return folder


def location(folder, category):
    if (not category or category in (".", "..", "未分类") or
            any(c in category for c in ("/", "\\", ":", "\0"))):
        raise ValueError("请右键选择一个已有分类，例如「代理人·成女」")
    config = join(folder, category)
    root = join(os.path.dirname(folder), STATE)
    if os.path.lexists(root):
        plain(root, True)
    info = join(root, digest(category.encode("utf-8")) + ".json")
    return config, root, info


def read_state(path, category):
    if not os.path.lexists(path):
        return None, {"version": 1, "category": category, "pins": []}
    raw = read_bytes(path, MAX * 8)
    item = json.loads(raw)
    if (not isinstance(item, dict) or item.get("version") != 1 or item.get("category") != category
            or not isinstance(item.get("pins"), list) or len(item["pins"]) > 5000
            or not all(valid(n) for n in item["pins"])):
        raise ValueError("角色位记录无效，已停止写入")
    return raw, item


def with_empty(manager, original, category):
    """Augment the copy returned to the UI. Never mutate the host's indexes."""
    actual = original(category)
    if not category or category == "未分类":
        return actual
    try:
        _, _, path = location(profile(), category)
        info = plain(path)
        key = info.st_mtime_ns, info.st_size, info.st_ino
        if _cache.get(path, (None,))[0] != key:
            _cache[path] = (key, read_state(path, category)[1]["pins"])
        refs = set(manager.get_reference_object_list(category))
        seen = {n.casefold() for n in actual}
        extra = [n for n in _cache[path][1] if n in refs and n.casefold() not in seen]
        return list(actual) + list(dict.fromkeys(extra))
    except (OSError, ValueError, TypeError, AttributeError):
        # A missing or unreadable profile must not hide the user's real Mods.
        return actual


# Only the old release wrote user classifications. Undo remains available
# for that release, with its original backup and stale-data checks.
class Legacy:
    def __init__(self, manager, category, refs):
        self.manager, self.category, self.refs = manager, category, refs
        self.folder = profile()
        self.config, self.root, self.path = location(self.folder, category)
        self.groups = self.snapshot()
        self.before = self.groups[category]
        self.raw, self.state = read_state(self.path, category)

    def snapshot(self):
        groups = {}
        for group in self.manager.get_reference_class_list():
            if group == "未分类":
                continue
            path = location(self.folder, group)[0]
            groups[group] = read_bytes(path)
            if references(groups[group]) != self.refs(group):
                raise ValueError("分类已在外部变更，请先在 D3dx 中刷新或重新登录")
        return groups

    def previous(self):
        last = self.state.get("last")
        if not isinstance(last, dict):
            raise ValueError("这个分类没有可撤销的建位记录")
        names, added, previous = last["names"], last["added"], last["previous"]
        before = last["before"].encode("utf-8")
        if (not all(isinstance(seq, list) and all(valid(n) for n in seq)
                    for seq in (names, added, previous))
                or not set(added) <= set(names) or len(before) > MAX
                or digest(before) != last["checksum"] or extend(before, added) != self.before):
            raise ValueError("分类已被修改或备份校验失败，保留当前文件")
        if any(self.manager.get_object_sha_list(name) for name in names):
            raise ValueError("已有角色位导入了 Mod，为保留归类，本次不撤销")
        return names, before, previous

    def undo(self):
        _, before, previous = self.previous()
        state = dict(self.state, pins=previous)
        del state["last"]
        self.commit(before, state)

    def commit(self, after, state):
        data = json.dumps(state, ensure_ascii=False, indent=2).encode("utf-8")
        if len(data) > MAX * 8:
            raise ValueError("角色位备份过大")
        if self.folder != profile():
            raise ValueError("登录用户已切换，请重新打开窗口")
        os.makedirs(self.root, exist_ok=True)
        plain(self.root, True)
        lock = join(self.root, "writing.lock")
        try:
            guard = open(lock, "xb")
        except FileExistsError:
            raise ValueError("另一个窗口正在写入，请稍后重试") from None
        try:
            if (profile() != self.folder or self.snapshot() != self.groups
                    or read_state(self.path, self.category)[0] != self.raw):
                raise ValueError("用户或数据已变化，请重新打开窗口")
            # Keep a byte-exact recovery copy outside classification. The host
            # treats every file inside classification as a separate category.
            if after != self.before:
                backup = join(self.root, digest(self.before) + ".bak")
                if not os.path.lexists(backup):
                    replace(backup, None, self.before)
                if read_bytes(backup) != self.before:
                    raise ValueError("备份校验失败，未改动分类")
                replace(self.config, self.before, after)
            try:
                replace(self.path, self.raw, data)
            except Exception:
                if after != self.before:
                    replace(self.config, after, self.before)
                raise
            _cache.pop(self.path, None)
        finally:
            guard.close()
            os.unlink(lock)


# Only the released roster can introduce names. Model metadata may refine a
# category, even if it also includes agents whose banners have not started.
WIKI = "https://wiki.biligame.com/zzz/%E8%A7%92%E8%89%B2%E5%9B%BE%E9%89%B4"
ENKA = "https://raw.githubusercontent.com/EnkaNetwork/API-docs/master/store/zzz/"
FALLBACK = "代理人·新实装"
KINDS = ("成女", "少女", "萝莉", "成男", "新实装")
DAY = 86400
BUNDLE = json.loads(read_bytes(join(os.path.dirname(os.path.abspath(__file__)), "agents.json")))
INCLUDED = BUNDLE["agents"]
PREVIOUS = set(BUNDLE["previous"])


def published(page):
    # Frozen builds of the manager do not always include html.parser.
    try:
        from html import unescape
    except ImportError:
        def unescape(text):
            return text.replace("&amp;", "&")
    text = page.decode("utf-8")
    count = re.search(r"共收录已实装角色(?:\s|<[^>]{1,150}>)*(\d{1,3})", text)
    names = [unescape(name).strip() for name in re.findall(
        r'<div\s+class="role-name">\s*<a\s[^>]{1,600}>([^<]{1,100})</a>', text)]
    if (not count or int(count[1]) != len(names) or len(set(names)) != len(names)
            or not PREVIOUS.union(INCLUDED).issubset(names) or len(names) > 300
            or not all(valid(n) and len(n) <= 40 for n in names)):
        raise ValueError("图鉴格式或实装数量变化，沿用已有名单")
    return [n for n in names if n not in PREVIOUS]


def fetch(url):
    # Import network modules lazily. Some bundled Python runtimes omit TLS.
    import urllib.request

    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self, *args):
            return None

    request = urllib.request.Request(url, headers={"User-Agent": "ZZZHashHelper/1.2.0"})
    with urllib.request.build_opener(NoRedirect).open(request, timeout=8) as response:
        data = response.read(4 * MAX + 1)
        if response.status != 200 or len(data) > 4 * MAX:
            raise ValueError("公开资料响应异常")
        return data


def model_types():
    avatars = json.loads(fetch(ENKA + "avatars.json"))
    names = json.loads(fetch(ENKA + "locs.json"))["zh-cn"]
    kinds = {}
    for item in avatars.values():
        key = item["Name"]
        info = re.match(r"Avatar_(Female|Male)_Size0([0-3])_", key)
        if info and key in names:
            kinds[names[key]] = ("成男" if info[1] == "Male" else
                                 ("萝莉", "萝莉", "少女", "成女")[int(info[2])])
    return kinds


def synchronize(current):
    names = published(fetch(WIKI))
    result = current.copy()
    missing = [name for name in names if result.get(name, "新实装") == "新实装"]
    if missing:
        try:
            models = model_types()
        except Exception:
            models = {}
        for name in missing:
            result[name] = models.get(name, "新实装")
    return result


def cache_paths(folder):
    directory = join(os.path.dirname(folder), STATE)
    if os.path.lexists(directory):
        plain(directory, True)
    return directory, join(directory, "released-v1.json")


def read_roster(folder):
    _, path = cache_paths(folder)
    if not os.path.lexists(path):
        return None, INCLUDED.copy(), 0
    raw = read_bytes(path)
    value = json.loads(raw)
    if not isinstance(value, dict) or value.get("schema") != 1:
        raise ValueError("实装名单缓存格式有误")
    rows, checked = value["agents"], value["checked"]
    if (not isinstance(rows, dict) or len(rows) > 300 or
            not all(valid(name) and name not in PREVIOUS and kind in KINDS for name, kind in rows.items())
            or not isinstance(checked, int) or checked < 0 or checked > time.time() + 600):
        raise ValueError("实装名单缓存无效")
    rows.update(INCLUDED)
    return raw, rows, checked


def store_roster(folder, raw, rows, checked):
    directory, path = cache_paths(folder)
    os.makedirs(directory, exist_ok=True)
    plain(directory, True)
    data = json.dumps(dict(schema=1, checked=checked, agents=rows), ensure_ascii=False).encode()
    replace(path, raw, data)


def is_zzz(folder, groups):
    name = os.path.basename(os.path.dirname(folder)).lower()
    if "绝区零" in name or "绝區零" in name or "zzz" in name or "zzmi" in name:
        return True
    if "绳匠" in groups or "邦布" in groups:
        return True
    return any(g.startswith("代理人") for g in groups) and len(
        {n for refs in groups.values() for n in refs if n in PREVIOUS or n in INCLUDED}) >= 2


def layout(rows, groups):
    """Resolve a single group per agent. Existing exact and wildcard rules win."""
    locations = {}
    for name, kind in rows.items():
        exact = [g for g, refs in groups.items() if name in refs]
        matches = exact or [g for g, refs in groups.items()
                            if any(fnmatch.fnmatchcase(name, key) for key in refs)]
        if matches:
            locations[name] = matches[0]
            continue
        target = next((g for g in groups if re.sub(r"[ ·•・.．_-]", "", g) == "代理人" + kind), None)
        locations[name] = target or next((g for g in ("代理人", "角色") if g in groups), FALLBACK)
    return locations


class Roster:
    def __init__(self, manager, ui):
        self.manager, self.ui = manager, ui
        self.classes = manager.get_class_list
        self.objects = manager.get_object_list
        self.refs = manager.get_reference_object_list
        self.predict = manager.object_name_class_prediction
        self.folder = None
        self.rows, self.checked = {}, 0
        self.raw, self.worker, self.result = None, None, None
        self.status = ""
        self.retry = 0
        self.window = None
        self.displayed = None

    def current(self):
        try:
            folder = profile()
            groups = {g: self.refs(g) for g in self.manager.get_reference_class_list() if g != "未分类"}
            if not is_zzz(folder, groups):
                self.folder = None
                return {}
            if folder != self.folder:
                self.folder, self.retry = folder, 0
                try:
                    self.raw, self.rows, self.checked = read_roster(folder)
                    self.status = "已读取上次同步的名单" if self.raw else "已加载内置名单"
                except Exception:
                    self.raw, self.rows, self.checked = None, INCLUDED.copy(), 0
                    self.status = "缓存读取失败，使用内置名单"
            return layout(self.rows, groups)
        except (OSError, ValueError, TypeError, AttributeError):
            self.folder = None
            return {}

    def get_classes(self):
        groups = self.classes()
        if FALLBACK in self.current().values() and FALLBACK not in groups:
            groups = list(groups)
            groups.insert(groups.index("未分类") if "未分类" in groups else len(groups), FALLBACK)
        return groups

    def get_objects(self, class_):
        actual = with_empty(self.manager, self.objects, class_)
        locations = self.current()
        if not locations:
            return actual
        if class_ == "未分类":
            return [n for n in actual if n not in locations]
        return actual + [n for n, group in locations.items() if group == class_ and n not in actual]

    get_objects._zzz_auto = True

    def get_refs(self, class_):
        original = self.refs(class_)
        return original + [n for n, group in self.current().items() if group == class_ and n not in original]

    def prediction(self, object_name):
        original = self.predict(object_name)
        if original:
            return original
        group = self.current().get(object_name)
        return [group] if group else []

    def redraw(self):
        self.ui.update_classification_list()
        self.ui.update_objects_list()

    def start(self):
        if self.worker or not self.current():
            return
        origin, rows = self.folder, self.rows.copy()

        def download():
            try:
                self.result = origin, synchronize(rows), ""
            except Exception:
                self.result = origin, None, "图鉴暂不可用，已保留上次名单"

        self.status = "正在核对公开实装图鉴…"
        self.worker = threading.Thread(target=download, daemon=True)
        self.worker.start()

    def poll(self):
        active = self.current()
        if self.folder != self.displayed:
            self.displayed = self.folder
            if active:
                self.redraw()
        if self.worker and not self.worker.is_alive():
            self.worker = None
            origin, rows, status = self.result
            self.result = None
            if active and self.folder == origin:
                if rows is None:
                    self.status, self.retry = status, time.time() + 3600
                else:
                    self.checked, self.rows = int(time.time()), rows
                    try:
                        store_roster(origin, self.raw, rows, self.checked)
                        self.raw, _, _ = read_roster(origin)
                        self.status = "实装名单已更新"
                    except Exception:
                        self.status = "本次已更新，无法保存本地缓存"
                    if active != self.current():
                        self.redraw()
        if active and not self.worker and time.time() >= max(self.checked + DAY / 2, self.retry):
            self.start()
        if self.window and self.window.winfo_exists():
            self.render()

    def tick(self):
        try:
            self.poll()
        finally:
            self.ui.master.after(750 if self.worker else 4000, self.tick)

    def render(self):
        places = self.current()
        stamp = time.strftime("%m-%d %H:%M", time.localtime(self.checked)) if self.checked else ""
        info = self.status + ("   ·   " + stamp if stamp else "")
        self.hint.configure(text=info if places else "请登录绝区零用户")
        self.button.configure(state="disabled" if self.worker or not places else "normal")
        if self.shown != places:
            self.shown = places
            self.table.delete(*self.table.get_children())
            for name, group in reversed(list(places.items())):
                self.table.insert("", "end", values=(name, group))

    def show(self):
        if self.window and self.window.winfo_exists():
            self.window.lift()
            return
        win = self.window = tk.Toplevel(self.ui.master)
        win.title("绝区零 · 实装角色")
        win.transient(self.ui.master.winfo_toplevel())
        box = ttk.Frame(win, padding=18)
        box.pack(fill="both", expand=True)
        ttk.Label(box, text="自动加入实装角色", font=("Microsoft YaHei UI", 14, "bold")).pack(anchor="w")
        ttk.Label(box, text="从 3.4 起自动显示新角色。选中角色后即可拖入 Mod。").pack(anchor="w", pady=(7, 14))
        frame = ttk.Frame(box)
        frame.pack(fill="both", expand=True)
        self.table = ttk.Treeview(frame, columns=("name", "group"), show="headings", height=5)
        for key, label in (("name", "角色"), ("group", "所在分类")):
            self.table.column(key, width=226, anchor="center")
            self.table.heading(key, text=label)
        scroll = ttk.Scrollbar(frame, orient="vertical", command=self.table.yview)
        self.table.configure(yscrollcommand=scroll.set)
        scroll.pack(side="right", fill="y")
        self.table.pack(side="left", fill="both", expand=True)
        ttk.Label(box, text="每 12 小时检查 BWIKI，分类参考 Enka。原分类文件保持不变。").pack(anchor="w", pady=(13, 9))
        actions = ttk.Frame(box)
        actions.pack(fill="x")
        self.hint = ttk.Label(actions)
        self.hint.pack(side="left")
        self.button = ttk.Button(actions, text="检查更新", command=lambda: (self.start(), self.render()))
        self.button.pack(side="right")
        win.bind("<Escape>", lambda _: win.destroy())
        self.shown = None
        self.render()
        return win

    def undo(self):
        try:
            group = self.ui.value_classification_item
            entry = Legacy(self.manager, group, self.refs)
            names, _, _ = entry.previous()
            if messagebox.askokcancel("撤销旧版建位", "撤销 1.1 版手动添加的角色位？\n" + "、".join(names[:12]),
                                      parent=self.ui.master):
                entry.undo()
                self.manager.update_reference_classification()
                self.redraw()
        except Exception as exc:
            messagebox.showerror(TITLE, str(exc), parent=self.ui.master)

    def has_legacy(self, category):
        try:
            return bool(read_state(location(profile(), category)[2], category)[1].get("last"))
        except Exception:
            return False

    def install(self):
        menu = self.ui.treeview_classification_menu
        menu.add_label("查看实装角色…", self.show, group=120, order=1)
        menu.add_label("撤销旧版建位", self.undo, group=120, condition=self.has_legacy, need_value=True, order=2)
        self.manager.get_object_list = self.get_objects
        self.manager.get_class_list = self.get_classes
        self.manager.get_reference_object_list = self.get_refs
        self.manager.object_name_class_prediction = self.prediction
        self.ui.master.after(500, self.tick)


def main():
    import core
    manager = core.module.mods_manage
    if getattr(manager.get_object_list, "_zzz_auto", False):
        return
    roster = Roster(manager, core.window.interface.mods_manage)
    roster.install()
