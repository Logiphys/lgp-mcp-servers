"""Generate one stdio server from the checked-in Go templates."""

import os
import re
import shutil
import subprocess
import sys
from pathlib import Path
from tempfile import TemporaryDirectory

TEMPLATE = Path(__file__).parent / "server"


def updated_readme(readme: str, server: str, count: int) -> str:
    rows = list(re.finditer(r"^\| `([a-z0-9-]+-mcp)` \| [^|]+ \| (\d+) \| .+\|$", readme, re.M))
    if not rows or any(row[1] == server for row in rows):
        raise SystemExit("Missing server table or duplicate README entry")
    end = rows[-1].end()
    readme = readme[:end] + f"\n| `{server}` | Local | {count} | Read-only process ping |" + readme[end:]
    total = sum(int(row[2]) for row in rows) + count
    text, matches = re.subn(
        r"\*\*\d+ tools\*\* across \*\*\d+ MCP servers\*\*",
        f"**{total} tools** across **{len(rows) + 1} MCP servers**",
        readme,
    )
    if matches != 1:
        raise SystemExit("Missing or ambiguous README totals")
    return text


def generate(name: str) -> None:
    if not re.fullmatch(r"[a-z][a-z0-9]*(?:-[a-z0-9]+)*", name) or name.endswith("-mcp"):
        raise SystemExit("Use a lowercase slug without the -mcp suffix, e.g. NAME=demo-api")
    package = name.replace("-", "")
    server = name + "-mcp"
    cmd, pkg = Path("cmd", server), Path("pkg", package)
    if (
        package in {"main", "init", "vendor", "internal", "testdata"}
        or os.path.lexists(cmd)
        or os.path.lexists(pkg)
    ):
        raise SystemExit(f"Reserved or existing target: {cmd} or {pkg}")

    with TemporaryDirectory(dir=".") as scratch:
        stage = Path(scratch)
        for file in ("main.go", "tools.go", "tools_test.go"):
            source = (TEMPLATE / (file + ".tmpl")).read_text()
            (stage / file).write_text(source.replace("PACKAGE", package).replace("SERVER", server))
        subprocess.run(["gofmt", "-w", str(stage)], check=True)
        tools = (stage / "tools.go").read_text().count("mcp.NewTool(")
        tools += (stage / "main.go").read_text().count("mcputil.RegisterServerInfoTool(")
        readme = Path("README.md")
        (stage / readme).write_text(updated_readme(readme.read_text(), server, tools))
        shutil.copytree(TEMPLATE / "locales", stage / "locales")
        cmd.mkdir()
        try:
            pkg.mkdir()
            try:
                (stage / "main.go").rename(cmd / "main.go")
                for file in ("tools.go", "tools_test.go", "locales"):
                    (stage / file).rename(pkg / file)
                (stage / readme).replace(readme)
            except OSError:
                shutil.rmtree(pkg)
                raise
        except OSError:
            shutil.rmtree(cmd)
            raise
    print(f"Created {cmd} and {pkg}. Run make build-{server} and make verify.")


if __name__ == "__main__":
    generate(sys.argv[1])
