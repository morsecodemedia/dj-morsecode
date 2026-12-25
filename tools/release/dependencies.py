"""Write a CycloneDX inventory of modules linked into a packaged Go binary."""

import json
import pathlib
import subprocess
import sys
from urllib.parse import quote


def component(module, kind="library"):
    actual = module.get("Replace") or module
    name = actual["Path"]
    version = actual.get("Version", "(devel)")
    ref = f"pkg:golang/{quote(name, safe='/')}@{quote(version, safe='')}"
    return {
        "type": kind,
        "name": name,
        "version": version,
        "purl": ref,
        "bom-ref": ref,
    }


def main(binary, version, output):
    info = json.loads(subprocess.check_output(["go", "version", "-m", "-json", binary]))
    root = component({"Path": info["Main"]["Path"], "Version": version}, "application")
    dependencies = [component(module) for module in info.get("Deps", [])]
    document = {
        "bomFormat": "CycloneDX",
        "specVersion": "1.5",
        "version": 1,
        "metadata": {"component": root},
        "components": dependencies,
        "dependencies": [
            {"ref": root["bom-ref"], "dependsOn": [entry["bom-ref"] for entry in dependencies]}
        ],
    }
    pathlib.Path(output).write_text(json.dumps(document, indent=2) + "\n")


if __name__ == "__main__":
    main(*sys.argv[1:])
