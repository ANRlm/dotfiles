"""离线自检：python3 test.py"""
import json, tempfile
from pathlib import Path
import server

schema = server.parse_schema("\n## Configuration\n### General\n| Key | Default | What | When |\n|--|--|--|--|\n"
                             "| `style` | `\"rail\"` | `rail` or `frame` | Always |\n| `toolColors` | `{ \"bash\": \"bashMode\" }` | Map | Tool boxes |\n## Next\n")
assert [(s["group"], s["key"], s["default"]) for s in schema] == [("General", "style", "rail"), ("General", "toolColors", {"bash": "bashMode"})]

with tempfile.TemporaryDirectory() as tmp:
    real = Path(tmp, "real.json")
    real.write_text('{"theme": "dark", "packages": ["npm:pi-tidy"], "tidy": {"style": "rail"}}')
    server.SETTINGS = Path(tmp, "settings.json")
    server.SETTINGS.symlink_to(real)
    server.save_tidy({"style": "frame", "futureKey": 1})
    assert server.SETTINGS.is_symlink()
    assert json.loads(real.read_text()) == {"theme": "dark", "packages": ["npm:pi-tidy"], "tidy": {"style": "frame", "futureKey": 1}}
    assert json.loads(Path(tmp, "real.json.bak").read_text())["tidy"] == {"style": "rail"}
    server.save_tidy({})
    assert json.loads(real.read_text()) == {"theme": "dark", "packages": ["npm:pi-tidy"]}
print("ok")
import shutil
shutil.rmtree(server.WORK, ignore_errors=True)
