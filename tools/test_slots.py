"""Offline roster, classification, profile isolation and v1.1 compatibility."""
import html
import json
from pathlib import Path
import sys
import tempfile
import time
from types import SimpleNamespace as NS
import unittest
from unittest.mock import patch

from plugins.ZZZSlots import main as slots


class Manager:
    def __init__(self, folder):
        self.refs = {f.name: slots.references(f.read_bytes()) for f in folder.iterdir()}
        self.live = {group: [] for group in self.refs}
        self.live["未分类"] = []

    def get_object_list(self, category):
        return self.live.get(category, []).copy()

    def get_reference_object_list(self, category):
        return self.refs.get(category, []).copy()

    def get_reference_class_list(self):
        return list(self.refs)

    def get_class_list(self):
        return list(self.live)

    def get_object_sha_list(self, name):
        return [1] if any(name in row for row in self.live.values()) else []

    def object_name_class_prediction(self, name):
        return [g for g, refs in self.refs.items() if name in refs]


def page(*extra):
    names = list(slots.PREVIOUS) + list(slots.INCLUDED) + list(extra)
    body = "".join('<div class="role-name"><a href="/zzz/X">%s</a></div>' % html.escape(n) for n in names)
    return ('未实装 <a>预告</a> 共收录已实装角色<big><span>%s</span></big>名' % len(names) + body).encode()


class TestRoster(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.cat = Path(tmp.name) / "home/绝区零(双击进入)/classification"
        self.cat.mkdir(parents=True)
        self.group = "代理人·成女"
        self.config = self.cat / self.group
        self.before = "席德\r\n仪玄".encode()
        self.config.write_bytes(self.before)
        (self.cat / "代理人·少女").write_bytes("安比".encode())
        self.env = NS(directory=NS(classification=self.cat))
        self.enterContext(patch.dict(sys.modules, {"core": NS(userenv=self.env)}))
        self.manager = Manager(self.cat)
        self.manager.live[self.group] = ["席德"]
        self.view = slots.Roster(self.manager, NS(update_classification_list=lambda: None,
                                                 update_objects_list=lambda: None))

    def test_no_custom_input_or_writes(self):
        self.assertEqual(self.view.get_objects(self.group), ["席德", "挽昼"])
        self.assertEqual(self.view.get_objects("代理人·少女"), ["知更鸟"])
        self.assertEqual(self.view.prediction("挽昼"), [self.group])
        self.assertIn("知更鸟", self.view.get_refs("代理人·少女"))
        self.assertEqual(self.config.read_bytes(), self.before)
        self.assertFalse((self.cat.parent / slots.STATE).exists())
        self.manager.live["未分类"].extend(["挽昼", "其他"])
        self.assertEqual(self.view.get_objects("未分类"), ["其他"])
        self.assertEqual(self.manager.live["未分类"], ["挽昼", "其他"])
        self.manager.live[self.group].append("挽昼")
        self.assertEqual(self.view.get_objects(self.group).count("挽昼"), 1)

    def test_reference_and_fallback(self):
        self.manager.refs["特殊"] = ["挽昼", "知更*"]
        self.assertEqual(self.view.get_objects("特殊"), ["挽昼", "知更鸟"])
        self.assertEqual(self.view.get_objects(self.group), ["席德"])
        self.manager.refs.clear()
        self.assertIn(slots.FALLBACK, self.view.get_classes())
        self.assertIn("知更鸟", self.view.get_objects(slots.FALLBACK))

    def test_non_zzz_user(self):
        self.env.directory.classification = self.cat.parents[1] / "其他游戏/classification"
        self.env.directory.classification.mkdir(parents=True)
        self.manager.refs = {"角色": ["A"]}
        self.assertEqual(self.view.current(), {})
        with patch.object(slots, "fetch", side_effect=AssertionError):
            self.view.poll()
        self.assertIsNone(self.view.worker)
        self.assertEqual(self.view.get_objects("角色"), [])

    def test_publication_gate(self):
        self.assertEqual(slots.published(page()), list(slots.INCLUDED))
        for data in (page("重复", "重复"), page("*"), page(".."), b"<html></html>",
                     page().replace(b">64<", b">72<")):
            with self.assertRaises(ValueError):
                slots.published(data)
        with patch.object(slots, "fetch", return_value=page("新代理人")), patch.object(
                slots, "model_types", return_value={"预告": "成女", "新代理人": "成男"}):
            self.assertEqual(slots.synchronize(slots.INCLUDED), dict(slots.INCLUDED, 新代理人="成男"))

    def test_real_shape_online_and_cache(self):
        responses = {
            slots.WIKI: page("新代理人"),
            slots.ENKA + "avatars.json": json.dumps({"1": {"Name": "Avatar_Female_Size02_New"}}).encode(),
            slots.ENKA + "locs.json": json.dumps({"zh-cn": {"Avatar_Female_Size02_New": "新代理人"}}).encode()
        }
        with patch.object(slots, "fetch", side_effect=responses.__getitem__) as get:
            self.view.poll()
            self.view.worker.join()
            self.view.poll()
            self.view.poll()
            self.assertEqual(get.call_count, 3)
        self.assertIn("新代理人", self.view.get_objects("代理人·少女"))
        self.assertIn("新代理人", slots.Roster(self.manager, None).current())
        self.assertEqual(self.config.read_bytes(), self.before)
        with patch.object(slots, "fetch", side_effect=OSError):
            self.view.start()
            self.view.worker.join()
            self.view.poll()
        self.assertIn("新代理人", self.view.current())

    def test_model_unavailable_and_late_classification(self):
        with patch.object(slots, "fetch", return_value=page("新增")), patch.object(
                slots, "model_types", side_effect=OSError):
            rows = slots.synchronize(slots.INCLUDED)
        self.assertEqual(rows["新增"], "新实装")
        with patch.object(slots, "fetch", return_value=page("新增")), patch.object(
                slots, "model_types", return_value={"新增": "少女"}):
            self.assertEqual(slots.synchronize(rows)["新增"], "少女")

    def test_user_change_during_request(self):
        with patch.object(slots, "fetch", return_value=page()):
            self.view.start()
            self.view.worker.join()
        new = self.cat.parents[1] / "ZZZ2/classification"
        new.mkdir(parents=True)
        slots.store_roster(new, None, slots.INCLUDED, int(time.time()))
        self.env.directory.classification = new
        self.view.poll()
        self.assertFalse((self.cat.parent / slots.STATE).exists())

    def test_reject_linked_state(self):
        outside = self.cat.parents[2] / "elsewhere"
        outside.mkdir()
        try:
            (self.cat.parent / slots.STATE).symlink_to(outside, target_is_directory=True)
        except OSError:
            self.skipTest("symlink unavailable")
        with self.assertRaises(ValueError):
            slots.store_roster(self.cat, None, slots.INCLUDED, 1)
        self.assertFalse(list(outside.iterdir()))
        self.assertIn("挽昼", self.view.current())

    def test_legacy_pins_and_protected_undo(self):
        _, state, path = slots.location(str(self.cat), self.group)
        Path(state).mkdir()
        names = ["旧角色"]
        last = dict(before=self.before.decode(), names=names, added=names, previous=[],
                    checksum=slots.digest(self.before))
        Path(path).write_text(json.dumps(dict(version=1, pins=names, category=self.group, last=last)))
        self.config.write_bytes(slots.extend(self.before, names))
        self.manager.refs[self.group].extend(names)
        self.assertIn("旧角色", self.view.get_objects(self.group))
        entry = slots.Legacy(self.manager, self.group, self.view.refs)
        self.manager.live[self.group].append("旧角色")
        with self.assertRaises(ValueError):
            entry.undo()
        self.manager.live[self.group].remove("旧角色")
        entry.undo()
        self.assertEqual(self.config.read_bytes(), self.before)


if __name__ == "__main__":
    unittest.main()
