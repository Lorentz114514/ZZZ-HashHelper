"""Rebuild offline data from a local Git checkout. No models or textures are read."""
import argparse
import json
import re
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parents[1]
BASE = "e1673e89930025fdba89a687540bd5b944eb8b5f"
pattern = re.compile(r"^PlayerCharacterData/([^/]+)/hash\.json$", re.I)


def build(repo, head):
    def git(*args):
        return subprocess.check_output(["git", "-C", repo, *args])

    versions = {}
    active = {}
    commits = git("log", "--first-parent", "--reverse", "--format=%H %cs", head).decode().splitlines()
    for row in commits:
        commit, stamp = row.split()
        current = {}
        for record in git("ls-tree", "-rz", commit, "--", "PlayerCharacterData").split(b"\0"):
            if not record:
                continue
            obj, path = record.decode().split("\t", 1)
            m = pattern.fullmatch(path)
            if not m:
                continue
            name = m[1]
            blob = obj.split()[-1]
            current[name] = blob
            if active.get(name) == blob:
                continue
            parts = json.loads(git("cat-file", "blob", blob).decode("utf-8-sig"))
            versions.setdefault(name, []).append(dict(rev=commit, date=stamp, blob=blob, parts=parts))
        for name in active.keys() - current.keys():
            versions[name].append(dict(rev=commit, date=stamp, deleted=True))
        active = current

    def dump(obj):
        return json.dumps(obj, separators=(",", ":"), ensure_ascii=False)

    root = dict(schema=1, head=commit, date=stamp)
    out = dump(root)[:-1] + ',"agents":{\n'
    out += ",\n".join(dump(n) + ":[\n" + ",\n".join(map(dump, versions[n])) + "\n]" for n in sorted(versions))
    out += "\n}}\n"
    assert json.loads(out)["head"] == commit
    (HERE / "data" / "history.json").write_bytes(out.encode())
    print(f"{len(active)} active profiles, {sum(map(len,versions.values()))} revisions, {len(commits)} first-parent commits")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("repo", help="Local leotorrez/ZZ-Model-Importer-Assets repository")
    parser.add_argument("--head", default=BASE)
    args = parser.parse_args()
    build(args.repo, args.head)
