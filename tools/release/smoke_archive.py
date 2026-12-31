"""Install a package in a throwaway directory and exercise the shipped TUI."""

import errno
import json
import os
import signal
import pathlib
import pty
import select
import shutil
import struct
import subprocess
import sys
import tarfile
import tempfile
import time
import wave
from fcntl import ioctl
from termios import TIOCSWINSZ


def wait_for_screen(master, expected, deadline):
    screen = bytearray()
    while time.monotonic() < deadline:
        if select.select([master], [], [], 0.25)[0]:
            try:
                data = os.read(master, 16384)
            except OSError as exc:
                if exc.errno != errno.EIO:
                    raise
                break
            if not data:
                break
            screen.extend(data)
            if expected in screen:
                return
    raise RuntimeError(f"Packaged app did not display {expected!r}: {bytes(screen[-2000:])!r}")


def verify_archive_inventory(archive):
    suffix = ".tar.gz"
    if not archive.name.endswith(suffix):
        raise RuntimeError("Expected a DJ MorseCode release archive")
    name = archive.name.removesuffix(suffix)
    member_name = f"{name}/dependencies.cdx.json"
    published = archive.with_name(name + ".cdx.json").read_bytes()
    with tarfile.open(archive, "r:gz") as package:
        inventories = [m for m in package if m.name == member_name and m.isfile()]
        if len(inventories) != 1 or inventories[0].size > 4 * 1024 * 1024:
            raise RuntimeError("Expected one bounded dependency inventory in the archive")
        with package.extractfile(inventories[0]) as file:
            packaged = file.read()
    if packaged != published:
        raise RuntimeError("Archive and published dependency inventories differ")
    inventory = json.loads(packaged)
    if inventory.get("bomFormat") != "CycloneDX" or not inventory.get("components"):
        raise RuntimeError("Invalid CycloneDX dependency inventory")


def smoke(archive, work, shared=None, require_inventory=True, check_state=False, launch_only=False,
          upgrade_fixture=None):
    if require_inventory:
        verify_archive_inventory(archive)
    with tarfile.open(archive, "r:gz") as package:
        package.extractall(work, filter="data")
    root, = work.glob("dj-morsecode-*")
    required = ("README.md", "LICENSE") if launch_only else ("README.md", "LICENSE", "docs/USER-MANUAL.md")
    if require_inventory:
        required += ("dependencies.cdx.json",)
    for path in required:
        if not (root / path).is_file():
            raise RuntimeError(f"Archive is missing {path}")
    install = work / "bin"
    install.mkdir()
    dj = install / "dj"
    shutil.copy2(root / "dj", dj)
    player_config = work / "mpv"
    player_config.mkdir()
    (player_config / "mpv.conf").write_text("ao=null\n")
    state = work if shared is None else shared
    library = state / "library"
    library.mkdir(exist_ok=True)
    with wave.open(str(library / "release-silence.wav"), "wb") as fixture:
        fixture.setparams((1, 2, 8000, 0, "NONE", "not compressed"))
        fixture.writeframes(bytes(8000 * 2 * 8))
    env = {name: value for name, value in os.environ.items() if not name.startswith("DJ_MORSECODE_")}
    home = state / "home"
    home.mkdir(exist_ok=True)
    env.update(
        TERM="xterm-256color",
        HOME=str(home),
        DJ_MORSECODE_MUSIC_DIR=str(library),
        MPV_HOME=str(player_config),
        PATH=str(install) + os.pathsep + env.get("PATH", ""),
        XDG_CONFIG_HOME=str(state / "config"),
        XDG_CACHE_HOME=str(state / "cache"),
    )
    if not launch_only:
        subprocess.run(["dj", "doctor"], env=env, check=True, timeout=20)
    if check_state:
        subprocess.run(["dj", "state-check", "--strict"], env=env, check=True, timeout=20)
    if upgrade_fixture is not None:
        station_id, episode_id = upgrade_fixture
        calibration = subprocess.check_output(
            ["dj", "radio-lyric-calibrate", "list", station_id], env=env, timeout=20
        )
        if b"+350 ms endpoint offset" not in calibration:
            raise RuntimeError("Packaged app did not reopen the fixture catalog and calibration")
        audit = json.loads(subprocess.check_output(["dj", "offline-audit", "--json"], env=env, timeout=20))
        if not any(row["ID"] == episode_id and row["Complete"] and row["Transcript"] and row["Chapters"]
                   and not row.get("Issues") for row in audit["Episodes"]):
            raise RuntimeError("Packaged app did not reopen offline publisher metadata")
    journal_dir = home / "Library" / "Application Support" if sys.platform == "darwin" else state / "config"
    journal = journal_dir / "dj-morsecode" / "listening-history.jsonl"
    journal_offset = journal.stat().st_size if journal.exists() else 0
    pid, master = pty.fork()
    if pid == 0:
        os.chdir(work)
        ioctl(0, TIOCSWINSZ, struct.pack("HHHH", 30, 100, 0, 0))
        os.execvpe("dj", ["dj"], env)
    reaped = False
    try:
        wait_for_screen(master, b"DJ MORSECODE", time.monotonic() + 15)
        if not launch_only:
            os.write(master, b"t")
            wait_for_screen(master, b"l local music", time.monotonic() + 5)
            os.write(master, b"l")
            wait_for_screen(master, b"release-silence", time.monotonic() + 10)
            os.write(master, b"\r")
            deadline = time.monotonic() + 12
            while time.monotonic() < deadline:
                if journal.exists():
                    with journal.open("rb") as history:
                        history.seek(journal_offset)
                        lines = history.read().splitlines()
                    for line in lines:
                        if b"release-silence" not in line:
                            continue
                        try:
                            if "media" in json.loads(line):
                                break
                        except json.JSONDecodeError:
                            continue
                    else:
                        time.sleep(0.1)
                        continue
                    break
                time.sleep(0.1)
            else:
                raise RuntimeError("Packaged app did not confirm local fixture playback")
        os.write(master, b"q")
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline:
            child, code = os.waitpid(pid, os.WNOHANG)
            if child:
                reaped = True
                if not os.WIFEXITED(code) or os.WEXITSTATUS(code) != 0:
                    raise RuntimeError("Packaged app did not exit cleanly")
                break
            if select.select([master], [], [], 0.15)[0]:
                try:
                    os.read(master, 16384)
                except OSError as exc:
                    if exc.errno != errno.EIO:
                        raise
        else:
            raise RuntimeError("Packaged app did not shut down after q")
    finally:
        os.close(master)
        if not reaped:
            os.kill(pid, signal.SIGKILL)
            os.waitpid(pid, 0)


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="dj-release-") as scratch:
        smoke(pathlib.Path(sys.argv[1]), pathlib.Path(scratch))
