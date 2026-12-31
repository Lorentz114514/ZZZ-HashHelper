"""Run with a local numlinka source directory containing module/_mods_manage.py.

Exercise the original Tk views, menu dispatch, plugin loader, classification and
index code. Supply disposable fixtures in place of login, network, and game I/O.
Needs a display, ttkbootstrap, Pillow and pyperclip. No game required.
"""
import argparse
import importlib.util
import json
import os
from pathlib import Path
import shutil
import sys
import tempfile
import types
from types import SimpleNamespace as NS

import ttkbootstrap as tb

HERE = Path(__file__).resolve().parents[1]
parser = argparse.ArgumentParser()
parser.add_argument("src", type=Path)
parser.add_argument("--screens", type=Path)
parser.add_argument("--plugin", type=Path, default=HERE / "plugins/ZZZSlots")
args = parser.parse_args()
src = args.src.resolve()


def module(name, folder=None):
    mod = types.ModuleType(name)
    if folder:
        mod.__path__ = [str(folder)]
    sys.modules[name] = mod
    return mod


def load(name, path):
    spec = importlib.util.spec_from_file_location(name, src / path)
    obj = importlib.util.module_from_spec(spec)
    sys.modules[name] = obj
    spec.loader.exec_module(obj)
    return obj


def noop(*_, **kw):
    pass


core = module("core")
core.module = module("module", src / "module")
core.window = module("window")
core.window.annotation_toplevel = NS(withdraw=noop, update_position=noop)
widgets = module("widgets")
load("constant", "constant/__init__.py")
core.log = NS(debug=noop, info=noop, warn=print, error=print)
core.construct = NS(event=NS(set_event=noop))
core.module.extension = NS(item_text_conform=lambda value, q: q in value)
core.window.treeview_thumbnail = NS(get=lambda name: "")
core.window.interface = NS(plugins=NS(update=noop))
widgets.DynamicMenu = load("widgets.dynamic_menu", "widgets/dynamic_menu.py").DynamicMenu
Manager = load("module._mods_manage", "module/_mods_manage.py").ModsManage
Index = load("module._mods_index", "module/_mods_index.py").ModsIndex
View = load("window.mods_manage", "window/interface/mods_manage.py").ModsManage
plugins = load("module.plugins", "module/plugins.py")


def check_import_defaults(window, root, name):
    # Load the real import form's initialization path. Stop at file validation.
    module("libs").strutils = NS()
    module("additional")
    common = module("additional.add_mod")
    common.FILE_WRAN_SIZE = common.FILE_WRAN_SIZE_MARK = 0
    module("additional.add_mod2").keys = NS()
    module("additional.add_mod2.item_focus").focus_item = noop
    unit = load("additional.add_mod2.add_mod_unit", "additional/add_mod2/add_mod_unit.py")
    core.module.author_manage = NS(get_authors_list=lambda: [])
    view = NS(original_path=str(root / "missing.zip"), _set_sha=noop, _set_mistake=noop, _state_update=noop)
    for field in ("object", "grading", "author", "explain", "tags"):
        setattr(view, "v_" + field, tb.StringVar(window))
    for field in ("object", "grading", "author"):
        setattr(view, "w_combobox_" + field, tb.Combobox(window))
    unit.AddModUnit.calculate(view)
    assert name in view.w_combobox_object["values"]
    assert view.v_object.get() == name


def main(root):
    path = root / "home/绝区零"
    cat = path / "classification"
    mods = root / "resources/mods"
    work = path / "work/Mods"
    for p in [cat, mods, work, path / "modsIndex"]:
        p.mkdir(parents=True)
    shutil.copytree(args.plugin, root / "plugins/ZZZSlots")
    category = "代理人·成女"
    original = "仪玄\r\n席德\r\n格莉丝\r\n已有空位".encode("utf-8")
    (cat / category).write_bytes(original)
    (cat / "代理人·少女").write_text("安比\n影*\n", encoding="utf-8")
    (cat / "绳匠").write_text("哲\n铃\n", encoding="utf-8")
    core.userenv = NS(directory=NS(classification=str(cat), work_mods=str(work)))
    core.env = NS(directory=NS(resources=NS(mods=str(mods))), base=NS(plugins=str(root / "plugins")))
    man = core.module.mods_manage = Manager()
    idx = core.module.mods_index = Index()

    def add_real(name, key, active=False):
        (mods / key).write_bytes(b"fixture")
        f = path / "modsIndex" / (key + ".json")
        f.write_text(json.dumps({"mods": {key: {"object": name, "grading": "G", "name": "测试 Mod"}}}))
        idx.load(str(f), "json")
        if active:
            (work / key).mkdir()

    add_real("席德", "01", True)
    add_real("仪玄", "02")
    add_real("格莉丝", "03")
    man.refresh()
    window = tb.Window(themename="darkly")
    window.title("D3dx  /  角色位测试")
    window.geometry("1230x720+5+5")
    window.style.configure("Treeview", rowheight=44)
    errors = []
    window.report_callback_exception = lambda *err: errors.append(err)
    ui = core.window.interface.mods_manage = View(window)
    plugins.load_plugins()
    plug = plugins.PluginsData.alias_table["ZZZSlots"]
    plug.messagebox.askokcancel = lambda *a, **k: True
    plug.messagebox.showerror = plug.messagebox.showwarning = lambda *a, **k: errors.append(a)
    ui.update_classification_list()
    window.update()
    tree = ui.treeview_classification
    # Neither clicking a menu nor downloading a catalog is needed for these.
    plug.fetch = lambda url: (_ for _ in ()).throw(OSError("offline"))
    assert "挽昼" in man.get_object_list(category)
    assert "知更鸟" in man.get_object_list("代理人·少女")
    assert man.get_object_list("绳匠") == []
    for group, name in ((category, "挽昼"), ("代理人·少女", "知更鸟")):
        tree.focus(group)
        tree.selection_set(group)
        window.update()
        ui.update_objects_list()
        assert ui.treeview_objects.item(name, "text").endswith("[0/0]")
        assert man.object_name_class_prediction(name) == [group]
        assert name in man.get_reference_object_list(group)
        ui.treeview_objects.focus(name)
        ui.treeview_objects.selection_set(name)
        window.update()
        check_import_defaults(window, root, name)

    tree.focus(category)
    tree.selection_set(category)
    window.update()
    ui.update_objects_list()
    ui.treeview_objects.focus("挽昼")
    ui.treeview_objects.selection_set("挽昼")
    window.update()
    def snapshot(name, target):
        if args.screens:
            from PIL import ImageGrab
            args.screens.mkdir(parents=True, exist_ok=True)
            x0, y0 = target.winfo_rootx(), target.winfo_rooty()
            ImageGrab.grab(bbox=(x0, y0, x0 + target.winfo_width(), y0 + target.winfo_height())).save(
                args.screens / (name + ".png"))

    snapshot("created", window)
    x, y, w, h = tree.bbox(category)
    tree.event_generate("<Button-3>", x=x + 10, y=y + h // 2)
    window.update()
    menu = [m for m in tree.winfo_children() if m.winfo_class() == "Menu"][-1]
    assert menu.index("查看实装角色…") is not None
    menu.unpost()
    dialog = ui.treeview_classification_menu._table[120][0]["command"]()
    window.update()
    snapshot("slots", dialog)
    dialog.destroy()
    add_real("挽昼", "04")
    man.refresh()
    ui.update_objects_list()
    assert man.get_object_list(category).count("挽昼") == 1
    assert "挽昼" not in man.get_object_list("未分类")
    assert ui.treeview_objects.item("挽昼", "text").endswith("[1/1]")
    assert man.get_load_object_sha("席德") == "01" and (work / "01").is_dir()
    assert (cat / category).read_bytes() == original
    assert not errors, errors
    window.destroy()
    print("PASS", src.parent.name, "automatic slots, native Tk, import defaults, [0/0] -> [1/1], unchanged files")


if __name__ == "__main__":
    (HERE / "out").mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=HERE / "out") as tmp:
        main(Path(tmp))
