#!/usr/bin/env python3
"""Verify the committed public Stashes catalog and immutable .ndl/.stash files."""
from __future__ import annotations

import hashlib
import json
import re
import sys
import tarfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
INDEX_PATH = ROOT / "registry/index.json"
RELEASES_PATH = ROOT / "registry/releases.json"
IDENTITY = re.compile(r"^[a-z0-9][a-z0-9-]{0,63}$")
VERSION = re.compile(r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:[-+][0-9A-Za-z.-]+)?$")
ENTRY = re.compile(r"^[A-Za-z0-9_./-]+\.noqeri$")


def fail(message: str) -> None:
    raise ValueError(message)


def digest(path: Path) -> str:
    hasher = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            hasher.update(block)
    return "sha256:" + hasher.hexdigest()


def verify_archive(path: Path, entry: str) -> None:
    if path.is_symlink() or not path.is_file() or path.stat().st_size == 0:
        fail(f"missing or unsafe archive: {path.relative_to(ROOT)}")
    names: list[str] = []
    total = 0
    with tarfile.open(path, mode="r:gz") as archive:
        for member in archive:
            if not (member.isfile() or member.isdir()):
                fail(f"archive contains a link or special file: {path.name}:{member.name}")
            name = member.name
            parts = name.split("/")
            if not name or name.startswith("/") or "\\" in name or any(part in ("", ".", "..") for part in parts):
                fail(f"unsafe archive member: {path.name}:{name}")
            if member.isfile():
                total += member.size
                if member.size > 9 * 1024 * 1024 or total > 9 * 1024 * 1024:
                    fail(f"archive source budget exceeded: {path.name}")
            names.append(name)
    if "package.noqeri" not in names:
        fail(f"package.noqeri missing from {path.name}")
    if entry not in names:
        fail(f"declared entry {entry} missing from {path.name}")


def main() -> int:
    index = json.loads(INDEX_PATH.read_text(encoding="utf-8"))
    releases = json.loads(RELEASES_PATH.read_text(encoding="utf-8"))
    if index.get("protocol") != "nodules-v1" or index.get("packageFormat") != "ndl-1":
        fail("registry index protocol/package format is not nodules-v1/ndl-1")
    if releases.get("protocol") != "nodules-v1":
        fail("release catalog protocol mismatch")
    release_map = {}
    package_count = 0
    version_count = 0
    for package in index.get("packages", []):
        namespace, name = package.get("namespace"), package.get("name")
        if not IDENTITY.fullmatch(namespace or "") or not IDENTITY.fullmatch(name or ""):
            fail("invalid package identity")
        package_count += 1
        for version in package.get("versions", []):
            value = version.get("version", "")
            if not VERSION.fullmatch(value):
                fail(f"invalid version: {namespace}/{name}@{value}")
            declared_archive = version.get("archive", "")
            suffix = ".stash" if declared_archive.endswith(".stash") else ".ndl"
            archive_name = f"distribution/noqeri-{name}-{value}{suffix}"
            if version.get("archive") != archive_name or not ENTRY.fullmatch(version.get("entry", "")):
                fail(f"invalid archive metadata for {namespace}/{name}@{value}")
            archive = ROOT / archive_name
            actual = digest(archive)
            if version.get("archiveIntegrity") != actual:
                fail(f"integrity mismatch for {archive_name}")
            verify_archive(archive, version["entry"])
            key = f"{namespace}/{name}@{value}"
            release_map[key] = (archive_name, actual, version["entry"])
            version_count += 1
    for release in releases.get("releases", []):
        key = f"{release.get('package')}@{release.get('version')}"
        if key not in release_map:
            fail(f"release is absent from index: {key}")
        expected = release_map[key]
        if tuple(release.get(field) for field in ("archive", "archiveIntegrity", "entry")) != expected:
            fail(f"release metadata differs from index: {key}")
    if len(releases.get("releases", [])) != version_count:
        fail("release catalog does not cover every indexed version")
    print(f"registry verified: {package_count} packages, {version_count} releases, all archive hashes and paths valid")
    return 0


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, ValueError, json.JSONDecodeError, tarfile.TarError) as error:
        print(f"registry verification failed: {error}", file=sys.stderr)
        raise SystemExit(1)
