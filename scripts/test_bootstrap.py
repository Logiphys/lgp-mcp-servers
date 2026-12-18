"""Exercise a fresh server through the same stdio interface as the gateway."""

import json
import re
import secrets
import select
import shutil
import subprocess
from pathlib import Path

import pytest

from new_server import TEMPLATE, generate

ROOT = Path(__file__).resolve().parents[1]


def test_env_schema():
    schema = json.loads((ROOT / "config/env.schema.json").read_text())
    assert schema.pop("*") == {
        "optional": re.findall(r'os.Getenv\("(\w+)"', (ROOT / "pkg/config/config.go").read_text())
    }
    for folder in ("cmd", "pkg"):
        for source in (ROOT / folder).rglob("*.go"):
            if source.name.endswith("_test.go") or source == ROOT / "pkg/config/config.go":
                continue
            assert not re.search(r"\bos\.(?:Getenv|LookupEnv)\(", source.read_text()), source
    actual = {}
    for entry in (ROOT / "cmd").glob("*-mcp/main.go"):
        variables = {}
        for kind, function in (("required", "MustEnv"), ("optional", "OptEnv")):
            keys = sorted(re.findall(rf'config\.{function}\("(\w+)"', entry.read_text()))
            if keys:
                variables[kind] = keys
        if variables:
            actual[entry.parent.name] = variables
    assert actual == schema


def test_catalog_parity():
    for package in [TEMPLATE, *(ROOT / "pkg").iterdir()]:
        keys = set()
        for source in package.glob("*.go*"):
            keys.update(re.findall(r"^//go:embed locales/en/(\S+)", source.read_text(), re.M))
        locales = package / "locales"
        if keys or locales.exists():
            assert keys and (locales / "en").is_dir()
            for catalog in locales.iterdir():
                assert {file.name for file in catalog.glob("*.txt")} == keys, catalog
                assert all((catalog / key).read_text().strip() for key in keys), catalog


@pytest.mark.parametrize("name", ["", "../escape", "Bad", "demo-mcp", "datto-rmm", "mcputil", "main", "a--b"])
def test_reject_invalid_or_existing_target(name, tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)
    Path("cmd/datto-rmm-mcp").mkdir(parents=True)
    Path("pkg/mcputil").mkdir(parents=True)
    with pytest.raises(SystemExit):
        generate(name)
    assert list(Path("cmd").iterdir()) == [Path("cmd/datto-rmm-mcp")]
    assert list(Path("pkg").iterdir()) == [Path("pkg/mcputil")]


def test_new_server(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)
    for file in ("go.mod", "go.sum", "Makefile", "README.md", "CHANGELOG.md"):
        shutil.copy(ROOT / file, file)
    for directory in ("cmd", "pkg", "scripts"):
        shutil.copytree(ROOT / directory, directory)
    Path("config").mkdir()
    for file in ("config/kaseya-reviewed.json", "config/kaseya-followups.json"):
        shutil.copy(ROOT / file, file)
    slug = "sample-v2-" + secrets.token_hex(4)
    name = slug + "-mcp"
    generate(slug)
    with pytest.raises(SystemExit):
        generate(slug)
    subprocess.run(["make", "check-docs"], check=True)
    subprocess.run(["go", "test", "./pkg/" + slug.replace("-", "")], check=True)
    version = "v1.2.3"
    date = "2026-12-18T12:00:00Z"
    subprocess.run(["make", f"build-{name}", f"VERSION={version}", f"BUILD_DATE={date}"], check=True)
    with subprocess.Popen([f"dist/{name}"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, env={}) as proc:

        def request(method, params, number=None):
            message = {"jsonrpc": "2.0", "method": method, "params": params}
            if number is not None:
                message["id"] = number
            assert proc.stdin and proc.stdout
            proc.stdin.write(json.dumps(message).encode() + b"\n")
            proc.stdin.flush()
            if number is None:
                return {}
            assert select.select([proc.stdout], [], [], 10)[0], method
            response = json.loads(proc.stdout.readline())
            assert response["id"] == number and "error" not in response
            assert not response["result"].get("isError")
            return response["result"]

        try:
            init = request(
                "initialize",
                {
                    "protocolVersion": "2025-11-25",
                    "capabilities": {},
                    "clientInfo": {"name": "smoke", "version": "1"},
                },
                1,
            )
            assert init["serverInfo"]["name"] == name
            assert init["serverInfo"]["version"] == version
            request("notifications/initialized", {})
            tools = request("tools/list", {}, 2)["tools"]
            assert {tool["name"] for tool in tools} == {"ping", "server_info"}
            assert all(tool["annotations"]["readOnlyHint"] and tool["description"] for tool in tools)
            assert request("tools/call", {"name": "ping"}, 3)["content"][0]["text"] == "pong"
            info = json.loads(request("tools/call", {"name": "server_info"}, 4)["content"][0]["text"])
            assert (info["server"], info["version"], info["build_date"]) == (name, version, date)
            assert proc.stdin
            proc.stdin.close()
            assert proc.wait(timeout=10) == 0
        finally:
            if proc.poll() is None:
                proc.kill()
