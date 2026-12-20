#!/usr/bin/env python3
"""One-command atomic release tool for AgentSync/cli.

Dependency-free maintainer CLI. Every command prints one compact JSON envelope
so both humans and agents can run preflight checks or ship a release atomically.

Usage:
  python3 scripts/release.py check
  python3 scripts/release.py ship --version v1.2.3 [--dry-run] [--skip-push]
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
REPO_NAME = "AgentSync/cli"
STACK = "go"  # "rust" | "go"
BUMP_CARGO_FILES = []
CHECK_COMMANDS = [('go-vet', ['go', 'vet', './...']), ('go-test', ['go', 'test', './...'])]
SEMVER_RE = re.compile(r"^v(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)$")


def run(cmd: list[str], *, check: bool = True, capture: bool = True) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        cmd,
        cwd=ROOT,
        text=True,
        capture_output=capture,
        check=check,
    )


def git_output(*args: str) -> str:
    return run(["git", *args]).stdout.strip()


def current_branch() -> str:
    return git_output("rev-parse", "--abbrev-ref", "HEAD")


def is_clean() -> bool:
    return git_output("status", "--porcelain") == ""


def latest_tag() -> str | None:
    out = git_output("tag", "--sort=-creatordate")
    for line in out.splitlines():
        line = line.strip()
        if line:
            return line
    return None


def tag_exists(tag: str) -> bool:
    res = subprocess.run(["git", "rev-parse", "-q", "--verify", f"refs/tags/{tag}"], cwd=ROOT, capture_output=True)
    return res.returncode == 0


def bump_cargo_versions(semver: str) -> list[str]:
    changed: list[str] = []
    pat = re.compile(r'(^version\s*=\s*")([^"]+)(")', re.M)
    for rel in BUMP_CARGO_FILES:
        path = ROOT / rel
        if not path.is_file():
            continue
        raw = path.read_text(encoding="utf-8")
        new_raw, n = pat.subn(rf"\g<1>{semver}\g<3>", raw, count=1)
        if n == 1 and new_raw != raw:
            path.write_text(new_raw, encoding="utf-8")
            changed.append(rel)
    if changed:
        # Refresh Cargo.lock consistently with updated workspace crate versions.
        run(["cargo", "check", "--workspace", "--quiet"])
        if (ROOT / "Cargo.lock").is_file():
            changed.append("Cargo.lock")
    return changed


def emit(payload: dict, code: int = 0) -> None:
    print(json.dumps(payload, ensure_ascii=False))
    sys.exit(code)


def cmd_check(_args: argparse.Namespace) -> None:
    branch = current_branch()
    clean = is_clean()
    tag = latest_tag()
    steps = []
    for label, cmd in CHECK_COMMANDS:
        res = run(cmd, check=False)
        steps.append({
            "step": label,
            "ok": res.returncode == 0,
            "exit_code": res.returncode,
            "tail": (res.stdout + "\n" + res.stderr).strip().splitlines()[-10:],
        })
        if res.returncode != 0:
            emit({
                "ok": False,
                "repo": REPO_NAME,
                "command": "check",
                "branch": branch,
                "clean": clean,
                "latest_tag": tag,
                "steps": steps,
            }, code=1)
    emit({
        "ok": True,
        "repo": REPO_NAME,
        "command": "check",
        "branch": branch,
        "clean": clean,
        "latest_tag": tag,
        "steps": steps,
    })


def cmd_ship(args: argparse.Namespace) -> None:
    m = SEMVER_RE.fullmatch(args.version)
    if not m:
        emit({"ok": False, "repo": REPO_NAME, "error": f"invalid semver tag: {args.version} (expected vX.Y.Z)"}, code=2)
    semver = m.group(1)
    branch = current_branch()
    if branch != "main" and not args.allow_branch:
        emit({"ok": False, "repo": REPO_NAME, "error": f"must release from main (current: {branch})"}, code=2)
    if not is_clean():
        emit({"ok": False, "repo": REPO_NAME, "error": "working tree is dirty; commit or clean changes first"}, code=2)
    if tag_exists(args.version):
        emit({"ok": False, "repo": REPO_NAME, "error": f"tag already exists: {args.version}"}, code=2)

    if args.dry_run:
        emit({
            "ok": True,
            "repo": REPO_NAME,
            "command": "ship",
            "dry_run": True,
            "branch": branch,
            "version": args.version,
            "latest_tag": latest_tag(),
            "would_bump": BUMP_CARGO_FILES,
            "would_run_checks": [label for label, _ in CHECK_COMMANDS],
            "would_push": not args.skip_push,
        })

    # 1. Pre-release test/lint gate
    steps = []
    for label, cmd in CHECK_COMMANDS:
        res = run(cmd, check=False)
        steps.append({"step": label, "ok": res.returncode == 0, "exit_code": res.returncode})
        if res.returncode != 0:
            emit({
                "ok": False,
                "repo": REPO_NAME,
                "command": "ship",
                "failed_step": label,
                "tail": (res.stdout + "\n" + res.stderr).strip().splitlines()[-15:],
            }, code=1)

    # 2. Optional Cargo version bump & commit
    bumped: list[str] = []
    if STACK == "rust" and BUMP_CARGO_FILES:
        bumped = bump_cargo_versions(semver)
        if bumped:
            run(["git", "add", *bumped])
            run(["git", "commit", "-m", f"release: {args.version}"])

    # 3. Annotated tag
    run(["git", "tag", "-a", args.version, "-m", f"Release {args.version}"])

    # 4. Atomic push (main + tag)
    pushed = False
    if not args.skip_push:
        run(["git", "push", "--atomic", "origin", branch, args.version])
        pushed = True

    emit({
        "ok": True,
        "repo": REPO_NAME,
        "command": "ship",
        "branch": branch,
        "version": args.version,
        "commit": git_output("rev-parse", "--short", "HEAD"),
        "bumped_files": bumped,
        "steps": steps,
        "pushed": pushed,
    })


def main() -> None:
    parser = argparse.ArgumentParser(description=f"Atomic release CLI for {REPO_NAME}")
    sub = parser.add_subparsers(dest="subcommand", required=True)

    sub.add_parser("check", help="Run preflight cleanliness and test/lint gates")

    ship = sub.add_parser("ship", help="Validate, bump (if applicable), tag, and atomically push a release")
    ship.add_argument("--version", required=True, help="Release tag in vX.Y.Z format")
    ship.add_argument("--dry-run", action="store_true", help="Validate preconditions and print planned steps without mutating git")
    ship.add_argument("--skip-push", action="store_true", help="Create local commit/tag without pushing to origin")
    ship.add_argument("--allow-branch", action="store_true", help="Allow releasing from a non-main branch")

    args = parser.parse_args()
    if args.subcommand == "check":
        cmd_check(args)
    elif args.subcommand == "ship":
        cmd_ship(args)


if __name__ == "__main__":
    main()
