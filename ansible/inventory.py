#!/usr/bin/env python3
"""List every library in libs/ as an Ansible host."""
import json
from pathlib import Path

libs = Path(__file__).resolve().parent.parent / "libs"
configs = {
    path.parent.name: json.loads(path.read_text())
    for path in libs.glob("*/*.libsonnet-gen.json")
}
print(json.dumps({
    "libraries": {"hosts": sorted(configs)},
    "_meta": {"hostvars": {
        name: {
            "description": config.get("description", f"{name} jsonnet library"),
            "versions": [
                str(spec["output"])
                for spec in config.get("specs", [])
                if "output" in spec
            ],
        }
        for name, config in configs.items()
    }},
}))
