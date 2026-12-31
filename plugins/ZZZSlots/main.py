"""ZZZ HashHelper for numlinka/d3dxSkinManage. GPL-3.0-only.

Loaded via the host's plugins/<name>/main.py interface. No third-party imports,
network requests, shell commands, Mod indexes or game resources are required.
"""
import fnmatch
import hashlib
import json
import os
import stat
import tkinter as tk
from tkinter import ttk, messagebox

__version__ = "1.1.0"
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


def clean_list(names):
    result, seen = [], set()
    for name in names:
        name = name.strip()
        if not name or name.casefold() in seen:
            continue
        if not valid(name):
            raise ValueError("名称无效或含通配符，请检查「" + name[:80] + "」")
        result.append(name)
        seen.add(name.casefold())
    if not 0 < len(result) <= 100:
        raise ValueError("每次可创建 1 至 100 个角色位，每行一个名称")
    return result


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


def portraits(folder):
    """Check only known local avatar folders. Do not follow arbitrary INI paths."""
    local = join(os.path.dirname(folder), "thumbnail")
    base = os.path.dirname(os.path.dirname(os.path.dirname(folder)))
    paths = [(os.path.dirname(folder), ("thumbnail", "头像"))]
    try:
        plain(local, True)
        rules = read_bytes(join(local, "_redirection.ini")).decode("utf-8-sig")
        for line in rules.splitlines():
            line = line.strip().replace("\\", "/")
            if not line.startswith("[*] "):
                continue
            path = line[4:].strip().split("/")
            # get_ZZZ_images v1.0.5 can use the manager's shared thumbnail store.
            if (len(path) == 8 and path[:5] == ["..", "..", "..", "resources", "thumbnail"]
                    and path[-2:] == ["头像", "*"] and valid(path[5]) and len(paths) < 16):
                paths.append((base, tuple(path[3:-1])))
    except (ValueError, OSError):
        pass
    names = set()
    for parent, parts in paths:
        try:
            plain(parent, True)
            for component in parts:
                parent = join(parent, component)
                plain(parent, True)
            with os.scandir(parent) as files:
                for idx, f in enumerate(files):
                    if idx >= 3000:
                        break
                    name, ext = os.path.splitext(f.name)
                    if (ext.lower() in (".jpg", ".jpeg", ".png") and valid(name)
                            and not name.startswith((".", "_")) and f.is_file(follow_symlinks=False)):
                        names.add(name)
        except (ValueError, OSError):
            continue
    return sorted(names)


def candidates():
    """Use bundled aliases and optional local sync metadata, never call GitHub."""
    path = join(os.path.dirname(os.path.abspath(__file__)), "agents.json")
    records = json.loads(read_bytes(path))
    known = {row["id"].casefold() for row in records["agents"]}
    known.update(key.casefold() for key in records["outfits"])
    result = [(r["date"], r["name"], r["id"]) for r in records["agents"]]
    config = os.getenv("APPDATA")
    if config:
        try:
            raw = read_bytes(join(config, STATE, "catalog-v1.json"), 32 * MAX)
            data = json.loads(raw)
            library = data["Library"]
            # Go serializes this envelope with a compact raw JSON value last.
            payload = raw.partition(b',"Library":')[2][:-1]
            if (not payload or digest(payload) != data["SHA256"] or library["schema"] != 1
                    or json.loads(payload) != library):
                raise ValueError("bad cache")
            for key, versions in library["agents"].items():
                if (valid(key) and key.casefold() not in known and versions
                        and not versions[-1].get("deleted")
                        and isinstance(versions[0]["date"], str)):
                    result.append((versions[0]["date"], key, key))
        except (OSError, KeyError, TypeError, AttributeError, IndexError, ValueError):
            pass
    return sorted(result, key=lambda r: r[0], reverse=True)


class Slots:
    def __init__(self, manager, category):
        self.manager = manager
        self.category = category
        self.folder = profile()
        self.config, self.root, self.path = location(self.folder, category)
        self.groups = self.snapshot()
        if category not in self.groups:
            raise ValueError("分类不存在，请先在 D3dx 中添加分类")
        self.before = self.groups[category]
        self.raw, self.state = read_state(self.path, category)
        self.refs = references(self.before)
        self.patterns = [(g, pattern.casefold()) for g, raw in self.groups.items()
                         if g != category for pattern in references(raw)
                         if any(ch in pattern for ch in "*?[")]
        self.profile_name = os.path.basename(os.path.dirname(self.folder))
        self.used = {}
        self.live = {}
        for group, raw in self.groups.items():
            for name in references(raw):
                self.used.setdefault(name.casefold(), set()).add(group)
        for group in self.manager.get_class_list():
            for name in self.manager.get_object_list(group):
                self.live.setdefault(name.casefold(), set()).add(group)

    def snapshot(self):
        groups = {}
        for group in self.manager.get_reference_class_list():
            if group == "未分类":
                continue
            path = location(self.folder, group)[0]
            groups[group] = read_bytes(path)
            if references(groups[group]) != self.manager.get_reference_object_list(group):
                raise ValueError("分类已在外部变更，请先在 D3dx 中刷新或重新登录")
        return groups

    def options(self):
        # A hidden entry in this category is a better match than a catalog
        # alias. Other categories, the global pool and outfits are excluded.
        result, used = [], set(self.live) | set(self.used)
        for name in dict.fromkeys(self.refs):
            if valid(name) and name.casefold() not in self.live and not self.other_groups(name):
                result.append((name, "已有参照 · 可显示", ""))
        rows = candidates()
        labeled = {v.casefold() for _, name, key in rows for v in (name, key)}
        for name in portraits(self.folder):
            key = name.casefold()
            if key not in used and key not in labeled and not self.other_groups(name):
                result.append((name, "本地头像 · 请核对", ""))
                used.add(key)
        for stamp, name, key in rows:
            if name.casefold() in used or key.casefold() in used:
                continue
            if self.other_groups(name):
                continue
            result.append((name, stamp, key))
            used.update((name.casefold(), key.casefold()))
        return result

    def other_groups(self, name):
        live = self.live.get(name.casefold(), set()) - {self.category, "未分类"}
        groups = self.used.get(name.casefold(), set()) - {self.category}
        patterns = {g for g, rule in self.patterns if fnmatch.fnmatchcase(name.casefold(), rule)}
        return sorted(groups | patterns | live)

    def prepare(self, items):
        names, added, skipped = [], [], []
        folded = {n.casefold(): n for n in self.refs}
        for name in clean_list(items):
            name = folded.get(name.casefold(), name)
            if self.category in self.live.get(name.casefold(), set()):
                skipped.append(name)
                continue
            if "未分类" in self.live.get(name.casefold(), set()):
                raise ValueError("「%s」已有未分类的本地 Mod，请在管理器内修改分类参照" % name)
            other = self.other_groups(name)
            if other:
                raise ValueError("「%s」已归入或命中其他分类规则 · %s" % (name, "、".join(other)))
            names.append(name)
            if name not in self.refs:
                added.append(name)
        if not names:
            raise ValueError("所填角色位已经存在，无需重复创建")
        return names, added, skipped

    def save(self, items):
        names, added, _ = self.prepare(items)
        pins = list(dict.fromkeys([n for n in self.state["pins"] if n in self.refs] + names))
        if len(pins) > 5000:
            raise ValueError("该分类的角色位数量已达上限")
        record = {"before": self.before.decode("utf-8"), "names": names, "added": added,
                  "previous": self.state["pins"], "checksum": digest(self.before)}
        state = dict(self.state, pins=pins, last=record)
        self.commit(extend(self.before, added), state)
        return names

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


def refresh(slots, ui, name=None):
    """Re-read the classification only. A full host refresh can remove files."""
    if profile() != slots.folder:
        raise ValueError("用户环境已变化，请重新登录后查看")
    slots.manager.update_reference_classification()
    ui.update_classification_list()
    groups = ui.treeview_classification
    if not groups.exists(slots.category):
        ui.value_classification_search.set("")
        ui.update_classification_list()
    groups.selection_set(slots.category)
    groups.focus(slots.category)
    groups.see(slots.category)
    if name:
        ui.value_objects_search.set("")
    ui.update_objects_list()
    if name and ui.treeview_objects.exists(name):
        tree = ui.treeview_objects
        tree.selection_set(name)
        tree.focus(name)
        tree.see(name)
        tree.focus_set()
    if not name and not ui.sbin_get_select_objects():
        ui.sbin_clear_treeview_choices()


def finish(slots, ui, name=None):
    try:
        refresh(slots, ui, name)
    except Exception as exc:
        messagebox.showwarning(TITLE, "数据已经保存。列表刷新失败，请重新登录后查看。\n" + str(exc),
                               parent=ui.master)


class SlotDialog:
    def __init__(self, ui, slots):
        self.ui, self.slots = ui, slots
        self.rows = slots.options()
        win = self.win = tk.Toplevel(ui.master)
        win.title(TITLE + "   /   " + slots.category)
        win.transient(ui.master.winfo_toplevel())
        win.bind("<Escape>", lambda _: win.destroy())
        box = ttk.Frame(win, padding=18)
        box.pack(fill="both", expand=True)
        box.columnconfigure(0, weight=1)
        box.rowconfigure(3, weight=1)
        header = ttk.Frame(box)
        header.grid(row=0, column=0, sticky="ew")
        ttk.Label(header, text="新建角色位", font=("Microsoft YaHei UI", 14, "bold")).pack(side="left")
        ttk.Label(header, text=slots.profile_name + "    /    " + slots.category).pack(side="right")
        ttk.Label(box, text="搜索候选角色，或在下方直接输入名称。已收录的换装不会单独建位。").grid(
            row=1, column=0, sticky="w", pady=(8, 10))
        self.query = tk.StringVar(win)
        search = self.search = ttk.Entry(box, textvariable=self.query)
        search.grid(row=2, column=0, sticky="ew")
        search.bind("<Return>", lambda _: self.pick_first())
        self.query.trace_add("write", self.filter)
        frame = ttk.Frame(box)
        frame.grid(row=3, column=0, sticky="nsew", pady=(8, 0))
        # The main view may set a tall row height for its two-line entries.
        # Clamp our single-line table independently on smaller Windows displays.
        row = str(ttk.Style().lookup("Treeview", "rowheight"))
        pixels = max(42, int(row)) if row.isdecimal() else 48
        height = max(3, min(7, (win.winfo_screenheight() - 485) // pixels))
        table = self.table = ttk.Treeview(frame, show="headings", selectmode="extended",
                                         columns=("name", "key", "stamp"), height=height)
        for key, title, width in (("name", "角色", 156), ("key", "资料目录", 165),
                                  ("stamp", "首次收录 / 状态", 166)):
            table.column(key, width=width, minwidth=96)
            table.heading(key, text=title)
        bar = ttk.Scrollbar(frame, orient="vertical", command=table.yview)
        table.configure(yscrollcommand=bar.set)
        table.pack(side="left", fill="both", expand=True)
        bar.pack(side="right", fill="y")
        table.bind("<Double-Button-1>", self.double_click)
        table.bind("<Return>", lambda _: self.pick())
        controls = ttk.Frame(box)
        controls.grid(row=4, column=0, sticky="ew", pady=(9, 11))
        self.hint = ttk.Label(controls)
        self.hint.pack(side="left")
        self.add_button = ttk.Button(controls, text="加入清单 ↓", command=self.pick)
        self.add_button.pack(side="right")
        ttk.Label(box, text="待创建的角色名    ·    每行一个，可粘贴多个").grid(row=5, column=0, sticky="w")
        self.names = tk.Text(box, width=48, height=3, font="TkDefaultFont", wrap="none",
                             padx=8, pady=6, undo=True)
        self.names.grid(row=6, column=0, sticky="ew", pady=(6, 14))
        actions = ttk.Frame(box)
        actions.grid(row=7, column=0, sticky="ew")
        self.save_button = ttk.Button(actions, text="创建并选中", command=self.submit)
        self.save_button.pack(side="right")
        ttk.Button(actions, text="取消", command=win.destroy).pack(side="right", padx=10)
        ttk.Label(actions, text="仅修改此分类，保存前自动备份").pack(side="left")
        self.filter()
        win.update_idletasks()
        w, h = win.winfo_reqwidth(), win.winfo_reqheight()
        parent = ui.master.winfo_toplevel()
        x = parent.winfo_rootx() + (parent.winfo_width() - w) // 2
        y = parent.winfo_rooty() + (parent.winfo_height() - h) // 2
        win.geometry("+%d+%d" % (max(x, 0), max(y, 0)))
        win.grab_set()
        self.names.focus_set()

    def filter(self, *_):
        self.table.delete(*self.table.get_children())
        q = self.query.get().strip().casefold()
        for i, (name, stamp, key) in enumerate(self.rows):
            if q in (name + " " + key).casefold():
                self.table.insert("", "end", str(i), values=(name, key, stamp))
        count = len(self.table.get_children())
        self.hint.configure(text=(f"{count} 个候选    ·    双击添加，Ctrl 可多选" if count
                                  else "未找到候选，可在下方手填新名称"))

    def pick_first(self):
        items = self.table.get_children()
        if items:
            self.table.selection_set(items[0])
            self.pick()

    def double_click(self, event):
        row = self.table.identify_row(event.y)
        if row:
            self.table.selection_set(row)
            self.pick()

    def pick(self):
        existing = [s.strip() for s in self.names.get("1.0", "end").splitlines() if s.strip()]
        existing += [self.rows[int(i)][0] for i in self.table.selection()]
        self.names.delete("1.0", "end")
        self.names.insert("1.0", "\n".join(dict.fromkeys(existing)))
        self.names.see("end")

    def submit(self):
        try:
            items = self.names.get("1.0", "end").splitlines()
            if not any(s.strip() for s in items) and self.table.selection():
                items = [self.rows[int(i)][0] for i in self.table.selection()]
            names, added, skipped = self.slots.prepare(items)
            info = "%s  /  %s\n\n%s\n\n新增 %d 条分类参照，显示 %d 个已有空位。" % (
                self.slots.profile_name, self.slots.category, "、".join(names[:12]) +
                (" 等 %d 个角色" % len(names) if len(names) > 12 else ""),
                len(added), len(names) - len(added))
            if skipped:
                info += "\n已跳过 %d 个已存在的角色。" % len(skipped)
            if not messagebox.askokcancel("确认创建角色位", info, parent=self.win):
                return
            created = self.slots.save(items)
        except Exception as exc:
            messagebox.showerror(TITLE, str(exc), parent=self.win)
            return
        self.win.destroy()
        finish(self.slots, self.ui, created[0])


def main():
    import core
    ui = core.window.interface.mods_manage
    manager = core.module.mods_manage
    original = manager.get_object_list
    if getattr(original, "_zzz_slots", False):
        return

    def visible(class_):
        return with_empty(manager, original, class_)

    def show(category, undo=False):
        try:
            slots = Slots(manager, category)
            if not undo:
                return SlotDialog(ui, slots)
            names, _, _ = slots.previous()
            info = "%s  /  %s\n\n撤销上次创建的角色位？\n%s" % (
                slots.profile_name, category, "、".join(names[:12]))
            if messagebox.askokcancel("撤销上次建位", info, parent=ui.master):
                slots.undo()
                finish(slots, ui)
        except Exception as exc:
            messagebox.showerror(TITLE, str(exc), parent=ui.master)

    def selectable(value):
        return bool(value and value != "未分类")

    for method in ("get_class_list", "get_reference_class_list", "get_reference_object_list",
                   "get_object_sha_list", "update_reference_classification"):
        if not callable(getattr(manager, method, None)):
            raise RuntimeError("当前管理器缺少 " + method)
    menu = ui.treeview_classification_menu
    menu.add_label("新建角色位…", lambda: show(ui.value_classification_item), group=120,
                   condition=selectable, need_value=True, order=1)
    menu.add_label("撤销上次建位", lambda: show(ui.value_classification_item, True), group=120,
                   condition=selectable, need_value=True, order=2)
    ui.treeview_objects_menu.add_label("新建角色位…", lambda: show(ui.sbin_get_select_classification()),
                                      group=120, condition=lambda: selectable(ui.sbin_get_select_classification()))
    visible._zzz_slots = True
    manager.get_object_list = visible
