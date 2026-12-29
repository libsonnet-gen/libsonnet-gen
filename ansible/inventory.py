#!/usr/bin/env python3
"""List every library in libs/ as an Ansible host."""
import json
import re
from pathlib import Path


def version_key(value):
    parts = [int(p) if p.isdigit() else p for p in re.split(r"[.-]", value)]
    return (0, [p if isinstance(p, int) else -1 for p in parts], value)


def library_versions(name, config, lock_path):
    if config.get("specs"):
        return [str(spec["output"]) for spec in config["specs"] if "output" in spec]
    if lock_path.is_file():
        lock = json.loads(lock_path.read_text())
        entry = lock.get("libraries", {}).get(name, {})
        locked = [v for v in entry.get("versions", {}) if v]
        if locked:
            return sorted(locked, key=version_key, reverse=True)
    return [str(v).lstrip("v") for v in config.get("discover", {}).get("versions", [])]


libs = Path(__file__).resolve().parent.parent / "libs"
entries = {}
for path in libs.glob("*/*.libsonnet-gen.json"):
    name = path.parent.name
    entries[name] = (json.loads(path.read_text()), path.parent / "libsonnet-gen.lock")

print(json.dumps({
    "libraries": {"hosts": sorted(entries)},
    "_meta": {"hostvars": {
        name: {
            "description": config.get("description", f"{name} jsonnet library"),
            "versions": library_versions(name, config, lock_path),
        }
        for name, (config, lock_path) in entries.items()
    }},
}))
