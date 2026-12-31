"""Isolated ZZZSlots tests. Run from the project root with python -m unittest tools.test_slots."""
import hashlib
import json
import os
from pathlib import Path
import sys
import tempfile
from types import SimpleNamespace as NS
import unittest
from unittest.mock import patch

from plugins.ZZZSlots import main as slots


class Manager:
    def __init__(self, folder):
        self.refs = {f.name: slots.references(f.read_bytes()) for f in folder.iterdir() if f.is_file()}
        self.live = {group: [] for group in self.refs}

    def get_object_list(self, category):
        return slots.with_empty(self, lambda c: self.live[c].copy(), category)

    def get_reference_object_list(self, category):
        return self.refs[category]

    def get_reference_class_list(self):
        return list(self.refs)

    def get_class_list(self):
        return self.get_reference_class_list()

    def get_object_sha_list(self, name):
        return [1] if any(name in row for row in self.live.values()) else []


class SlotTest(unittest.TestCase):
    group = "代理人·成女"

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.cat = self.root / "home/ZZZ 用户/classification"
        self.cat.mkdir(parents=True)
        self.config = self.cat / self.group
        self.initial = "席德\r\n已有空位\r\n阿*".encode()
        self.config.write_bytes(self.initial)
        (self.cat / "其他").write_text("安比\n星见?\n*假日\n", encoding="utf-8")
        self.env = NS(directory=NS(classification=self.cat))
        self.enterContext(patch.dict(sys.modules, {"core": NS(userenv=self.env)}))
        self.enterContext(patch.dict(os.environ, {"APPDATA": str(self.root / "AppData")}))
        self.manager = Manager(self.cat)
        self.manager.live[self.group] = ["席德"]

    def open(self):
        return slots.Slots(self.manager, self.group)

    def reload(self):
        self.manager = Manager(self.cat)
        self.manager.live[self.group] = ["席德"]
        slots._cache.clear()

    def test_create_hide_restore(self):
        slot = self.open()
        self.assertEqual(slot.prepare(["席德", "新代理人", "已有空位", "新代理人"]),
                         (["新代理人", "已有空位"], ["新代理人"], ["席德"]))
        slot.save(["新代理人", "已有空位", "席德"])
        self.reload()
        self.assertEqual(self.manager.get_object_list(self.group), ["席德", "新代理人", "已有空位"])
        self.assertEqual(self.config.read_bytes(), self.initial + "\r\n新代理人\r\n".encode())
        self.assertEqual(len(list(self.cat.iterdir())), 2)
        self.assertEqual(next((self.cat.parent / slots.STATE).glob("*.bak")).read_bytes(), self.initial)
        with self.assertRaises(ValueError):
            self.open().prepare(["新代理人"])
        self.open().undo()
        self.reload()
        self.assertEqual(self.config.read_bytes(), self.initial)
        self.assertEqual(self.manager.get_object_list(self.group), ["席德"])

    def test_latest_undo_leaves_previous_and_real(self):
        self.open().save(["A"])
        self.reload()
        self.open().save(["B"])
        self.reload()
        self.open().undo()
        self.reload()
        self.assertEqual(self.manager.get_object_list(self.group), ["席德", "A"])
        self.manager.live[self.group].append("A")
        self.assertEqual(self.manager.get_object_list(self.group), ["席德", "A"])

    def test_invalid_names_wildcards_duplicates(self):
        for name in ["-?", "未分类", "../B", "*", "foo\nbar", "", "安比", "星见雅", "琪假日", "x"*81]:
            with self.subTest(name=name), self.assertRaises(ValueError):
                self.open().save([name])
        self.assertEqual(slots.clean_list([" ABC ", "abc", "", "中文"]), ["ABC", "中文"])
        self.assertFalse((self.cat.parent / slots.STATE).exists())

    def test_reject_changed_metadata(self):
        slot = self.open()
        self.config.write_bytes(b"elsewhere")
        with self.assertRaises(ValueError):
            slot.save(["目标"])
        self.assertEqual(self.config.read_bytes(), b"elsewhere")
        self.reload()
        self.open().save(["新角色"])
        self.config.write_bytes(b"edit")
        self.reload()
        with self.assertRaises(ValueError):
            self.open().undo()
        self.assertEqual(self.config.read_bytes(), b"edit")

    def test_user_isolation(self):
        first = self.open()
        second = self.root / "home/ZZZ 2/classification"
        second.mkdir(parents=True)
        (second / self.group).write_bytes(self.initial)
        self.env.directory.classification = second
        with self.assertRaises(ValueError):
            first.save(["新角色"])
        self.manager = Manager(second)
        self.open().save(["仅在第二个用户"])
        self.assertEqual(self.config.read_bytes(), self.initial)
        self.assertFalse((self.cat.parent / slots.STATE).exists())

    def test_rollback_if_record_fails(self):
        slot = self.open()
        replace = slots.replace

        def fail(path, original, data):
            if path == slot.path:
                raise OSError("out of space")
            replace(path, original, data)

        with patch.object(slots, "replace", fail), self.assertRaises(OSError):
            slot.save(["新角色"])
        self.assertEqual(self.config.read_bytes(), self.initial)
        self.assertFalse(Path(slot.path).exists())
        self.assertFalse((Path(slot.root) / "writing.lock").exists())

    def test_catalog_and_portrait_suggestions(self):
        thumb = self.cat.parent / "thumbnail"
        (thumb / "头像").mkdir(parents=True)
        (thumb / "头像/本地代理人.png").touch()
        (thumb / "头像/安比.png").touch()
        (thumb / "头像/洛克茜.png").touch()
        shared = self.root / "resources/thumbnail/ZZZ/头像"
        shared.mkdir(parents=True)
        (shared / "共享代理人.png").touch()
        (thumb / "_redirection.ini").write_text(
            "[*] ..\\..\\..\\resources\\thumbnail\\ZZZ\\头像\\*\n[*] ..\\other\\头像\\*", encoding="utf-8")
        payload = json.dumps({"schema": 1, "agents": {
            "NewAgent": [{"date": "2026-12-01"}], "Other": [{"deleted": True}],
            "EllenCampus": [{"date": "2026-11-11"}]}}).encode()
        key = hashlib.sha256(payload).hexdigest().encode()
        cache = Path(os.environ["APPDATA"]) / "ZZZHashHelper/catalog-v1.json"
        cache.parent.mkdir(parents=True)
        cache.write_bytes(b'{"SHA256":"' + key + b'","Library":' + payload + b'}')
        choices = [n for n, stamp, k in self.open().options()]
        for name in ["NewAgent", "已有空位", "本地代理人", "共享代理人", "洛克茜"]:
            self.assertEqual(choices.count(name), 1)
        for name in ["安比", "席德", "Other", "EllenCampus", "星见雅"]:
            self.assertNotIn(name, choices)
        cache.write_bytes(cache.read_bytes().replace(b"NewAgent", b"Damage"))
        self.assertNotIn("Damage", [n for n, _, _ in self.open().options()])

    def test_state_link(self):
        outside = self.root / "other"
        outside.mkdir()
        try:
            (self.cat.parent / slots.STATE).symlink_to(outside, target_is_directory=True)
        except OSError:
            self.skipTest("no symlink creation privilege")
        with self.assertRaises(ValueError):
            self.open().save(["角色"])
        self.assertEqual(os.listdir(outside), [])
        self.assertEqual(self.config.read_bytes(), self.initial)


if __name__ == "__main__":
    unittest.main()
