"""Rehearse a local archive upgrade against representative existing state."""

import argparse
import json
import pathlib
import sys
import tempfile

from smoke_archive import smoke


def rehearse(previous, current, rollback=False):
    with tempfile.TemporaryDirectory(prefix="dj-upgrade-") as directory:
        root = pathlib.Path(directory).resolve()
        old, new, shared = (root / name for name in ("previous", "current", "shared"))
        for folder in (old, new, shared):
            folder.mkdir()
        configuration = (
            shared / "home" / "Library" / "Application Support"
            if sys.platform == "darwin"
            else shared / "config"
        ) / "dj-morsecode"
        configuration.mkdir(parents=True)
        fixture = {
            "Kind": "track",
            "Ref": {
                "Source": {"Kind": "local", "URI": str(shared / "library")},
                "ID": "release-silence.wav",
                "Name": "release-silence.wav",
            },
            "Title": "Upgrade fixture",
        }
        seeded = {
            "media-queue.json": [fixture],
            "media-progress.json": {
                json.dumps(["local", "", str(shared / "library"), "release-silence.wav"], separators=(",", ":")): 1_000_000_000
            },
            "spoken-speed.json": 1.25,
        }
        for name, contents in seeded.items():
            (configuration / name).write_text(json.dumps(contents), encoding="utf-8")
        smoke(previous, old, shared=shared, require_inventory=False, launch_only=True)
        before = {name: (configuration / name).read_bytes() for name in seeded}
        smoke(current, new, shared=shared, require_inventory=False, check_state=True)
        for name, data in before.items():
            if json.loads((configuration / name).read_bytes()) != json.loads(data):
                raise RuntimeError(f"Upgraded build changed {name} during a read-only rehearsal")
        if rollback:
            rollback_dir = root / "rollback"
            rollback_dir.mkdir()
            expected = {file.name: file.read_bytes() for file in configuration.iterdir() if file.is_file()}
            smoke(previous, rollback_dir, shared=shared, require_inventory=False, check_state=True, launch_only=True)
            for name, data in expected.items():
                if (configuration / name).read_bytes() != data:
                    raise RuntimeError(f"Older build changed {name} during rollback rehearsal")
        print(json.dumps({"previous": previous.name, "current": current.name, "verified": list(before), "rollback": rollback}))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("previous", type=pathlib.Path)
    parser.add_argument("current", type=pathlib.Path)
    parser.add_argument("--rollback", action="store_true", help="check the older archive after the upgrade in isolated state")
    arguments = parser.parse_args()
    rehearse(arguments.previous.resolve(), arguments.current.resolve(), arguments.rollback)
