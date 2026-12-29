#!/usr/bin/env python3
"""danmalgi 개발 환경 점검·설치 도구.

    python tool/devenv.py whoami                 # 나는 누구이고 어떤 역할인가 (README.md 담당 표 기준)
    python tool/devenv.py check [--role ROLE]    # 필요한 도구가 있는지, 버전이 맞는지
    python tool/devenv.py install [--role ROLE]  # 무엇을 어떻게 설치할지 보여 준다 (실행하지 않음)
    python tool/devenv.py install --yes          # 실제로 설치한다

ROLE 은 backend, mobile, desktop 중 하나 이상(쉼표로 구분). 생략하면 whoami 결과를 쓴다.
도구 목록은 tool/requirements.toml 에 있다.
"""

from __future__ import annotations

import argparse
import fnmatch
import os
import re
import shutil
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path

if sys.version_info < (3, 11):
    sys.exit("Python 3.11 이상이 필요합니다.")

import tomllib

ROOT = Path(__file__).resolve().parent.parent
ROLES = ("backend", "mobile", "desktop")


def current_os() -> str:
    return {"win32": "windows", "darwin": "macos"}.get(sys.platform, "linux")


# --- 사람과 역할 -------------------------------------------------------------


@dataclass(frozen=True)
class Owner:
    name: str
    login: str
    role: str


def read_owners() -> list[Owner]:
    """README.md 의 '## 담당' 표에서 담당자를 읽는다. 경로 열의 첫 디렉터리가 역할이다."""
    text = (ROOT / "README.md").read_text(encoding="utf-8")
    _, _, section = text.partition("\n## 담당")
    section = section.split("\n## ", 1)[0]
    owners = []
    for line in section.splitlines():
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if len(cells) < 3:
            continue
        login = re.search(r"\[@([\w-]+)\]", cells[1])
        role = re.search(r"`([\w-]+)/", cells[2])
        if login and role and role.group(1) in ROLES:
            owners.append(Owner(cells[1].split("[")[0].strip(), login.group(1), role.group(1)))
    return owners


def run_text(cmd: list[str]) -> str | None:
    exe = shutil.which(cmd[0])
    if not exe:
        return None
    try:
        out = subprocess.run([exe, *cmd[1:]], capture_output=True, text=True, encoding="utf-8",
                             errors="replace", stdin=subprocess.DEVNULL, timeout=120)
    except (OSError, subprocess.TimeoutExpired):
        return None
    return out.stdout + out.stderr if out.returncode == 0 else None


def whoami() -> tuple[Owner | None, str]:
    """GitHub 로그인으로 찾고, 없으면 git user.name 으로 찾는다. (담당자, 근거) 를 돌려준다."""
    owners = read_owners()
    login = (run_text(["gh", "api", "user", "--jq", ".login"]) or "").strip()
    if login:
        found = next((o for o in owners if o.login.lower() == login.lower()), None)
        return found, f"GitHub 로그인 @{login}"
    name = (run_text(["git", "config", "user.name"]) or "").strip()
    found = next((o for o in owners if o.name == name), None) if name else None
    return found, f"git user.name '{name}'" if name else "gh 로그인과 git user.name 이 모두 없음"


def resolve_roles(arg: str | None) -> list[str]:
    if arg:
        roles = [r.strip() for r in arg.split(",") if r.strip()]
        bad = [r for r in roles if r not in ROLES]
        if bad:
            sys.exit(f"알 수 없는 역할: {', '.join(bad)} (가능: {', '.join(ROLES)})")
        return roles
    owner, basis = whoami()
    if not owner:
        sys.exit(f"README.md 담당 표에서 사용자를 찾지 못했습니다 ({basis}). --role 로 지정하세요.")
    return [owner.role]


# --- 도구 -----------------------------------------------------------------


@dataclass
class Tool:
    name: str
    roles: list[str]
    os: list[str] | None = None
    command: list[str] | None = None
    paths: list[str] = field(default_factory=list)
    version_regex: str | None = None
    version: str | None = None
    version_from: dict | None = None
    exact: bool = False
    install: dict = field(default_factory=dict)
    requires: list[str] = field(default_factory=list)
    note: str | None = None

    def required_version(self) -> str | None:
        """version_from 의 file(glob)에 맞는 파일들에서 읽은 버전 중 가장 높은 것. 없으면 version."""
        src = self.version_from
        if src:
            found = [m.group(1) for path in ROOT.glob(src["file"]) if path.is_file()
                     if (m := re.search(src["regex"], path.read_text(encoding="utf-8"), re.M))]
            if found:
                return max(found, key=version_key)
        return self.version


def load_requirements() -> tuple[list[Tool], dict[str, list[str]]]:
    data = tomllib.loads((ROOT / "tool" / "requirements.toml").read_text(encoding="utf-8"))
    return [Tool(name=name, **spec) for name, spec in data["tool"].items()], data.get("markers", {})


def load_tools(roles: list[str]) -> list[Tool]:
    wanted = {"common", *roles}
    return [t for t in load_requirements()[0]
            if wanted & set(t.roles) and (t.os is None or current_os() in t.os)]


# --- 프로젝트 표지 -----------------------------------------------------------

# 프로젝트가 있다는 표시가 되는 파일. 이 이름의 파일이 생기면 requirements.toml 의 [markers] 로 필요한 도구를 찾는다.
MARKER = re.compile(
    r"(^|/)(go\.mod|build\.gradle(\.kts)?|pom\.xml|pubspec\.yaml|package\.json|deno\.json|"
    r"Cargo\.toml|pyproject\.toml|requirements\.txt|Pipfile|Gemfile|Podfile|Package\.swift|"
    r"CMakeLists\.txt|[^/]+\.csproj|Makefile|Dockerfile|(docker-)?compose\.ya?ml|\.nvmrc|\.tool-versions)$")


def project_files() -> list[str]:
    """추적 중이거나 새로 추가된(ignore 되지 않은) 파일 목록. 복사만 하고 아직 커밋하지 않은 앱도 잡는다."""
    out = run_text(["git", "-C", str(ROOT), "ls-files", "--cached", "--others", "--exclude-standard"])
    return out.splitlines() if out else []


def role_of(path: str) -> str:
    top = path.split("/", 1)[0]
    return top if top in ROLES else "common"


def coverage_gaps(roles: list[str] | None = None) -> list[str]:
    """requirements.toml 에 반영되지 않은 프로젝트. roles 를 주면 그 역할(과 common)의 프로젝트만 본다."""
    tools, markers = load_requirements()
    by_name = {t.name: t for t in tools}
    gaps = []
    for path in project_files():
        role = role_of(path)
        if not MARKER.search(path) or (roles and role not in {"common", *roles}):
            continue
        pattern = next((p for p in markers if fnmatch.fnmatchcase(path, p)), None)
        if pattern is None:
            gaps.append(f"{path}: [markers] 에 이 프로젝트에 필요한 도구가 없다")
            continue
        for name in markers[pattern]:
            tool = by_name.get(name)
            if tool is None:
                gaps.append(f"{path}: [tool.{name}] 이 없다")
            elif role not in tool.roles and "common" not in tool.roles:
                gaps.append(f"{path}: [tool.{name}] 의 roles 에 {role} 역할이 없다")
    return gaps


def version_key(v: str) -> tuple[int, ...]:
    return tuple(int(x) for x in re.findall(r"\d+", v)[:3])


@dataclass
class Status:
    state: str  # ok, missing, outdated, mismatch
    found: str | None
    need: str | None


def check_tool(tool: Tool) -> Status:
    need = tool.required_version()
    if tool.paths:
        found = any(Path(os.path.expandvars(os.path.expanduser(p))).exists() for p in tool.paths)
        return Status("ok" if found else "missing", None, need)
    if not shutil.which(tool.command[0]):
        return Status("missing", None, need)
    out = run_text(tool.command) or ""
    m = re.search(tool.version_regex, out) if tool.version_regex else None
    found = m.group(1) if m else None
    if need and found:
        if tool.exact and version_key(found) != version_key(need):
            return Status("mismatch", found, need)
        if not tool.exact and version_key(found) < version_key(need):
            return Status("outdated", found, need)
    return Status("ok", found, need)


def install_command(tool: Tool, status: Status) -> list[str] | None:
    """이 OS 에서 쓸 설치 명령. 없으면 None (수동 안내)."""
    spec, osname = tool.install, current_os()
    upgrade = status.state != "missing"
    if osname == "windows" and "winget" in spec:
        verb = "upgrade" if upgrade else "install"
        return ["winget", verb, "--id", spec["winget"], "-e",
                "--accept-source-agreements", "--accept-package-agreements"]
    if osname == "macos" and ("brew" in spec or "brew_cask" in spec):
        verb = "upgrade" if upgrade else "install"
        if "brew_cask" in spec:
            return ["brew", verb, "--cask", spec["brew_cask"]]
        return ["brew", verb, spec["brew"]]
    if osname == "linux" and "apt" in spec:
        return ["sudo", "apt-get", "install", "-y", spec["apt"]]
    if "cmd" in spec:
        return [part.replace("{version}", status.need or "latest") for part in spec["cmd"]]
    return None


def refresh_path() -> None:
    """Windows 설치 프로그램이 바꾼 PATH 를 이 프로세스에 다시 읽어 들인다."""
    if os.name != "nt":
        return
    import winreg

    parts = []
    for hive, key in ((winreg.HKEY_LOCAL_MACHINE,
                       r"SYSTEM\CurrentControlSet\Control\Session Manager\Environment"),
                      (winreg.HKEY_CURRENT_USER, "Environment")):
        try:
            with winreg.OpenKey(hive, key) as k:
                parts.append(os.path.expandvars(winreg.QueryValueEx(k, "Path")[0]))
        except OSError:
            pass
    os.environ["PATH"] = os.pathsep.join([*parts, os.environ.get("PATH", "")])


# --- 출력 -----------------------------------------------------------------

LABEL = {"ok": "  OK", "missing": "없음", "outdated": "낮음", "mismatch": "다름"}  # 화면 폭 4칸으로 맞춤


def describe(tool: Tool, st: Status) -> str:
    found = st.found or ("있음" if st.state == "ok" else "-")
    need = (("=" if tool.exact else ">=") + st.need) if st.need else ""
    return f"  [{LABEL[st.state]}] {tool.name:<20} {found:<12} {need}"


def cmd_whoami(args) -> int:
    owner, basis = whoami()
    if not owner:
        print(f"README.md 담당 표에서 사용자를 찾지 못했습니다 ({basis}).")
        return 1
    print(f"{owner.name} (@{owner.login}) → {owner.role}   [{basis}]")
    return 0


def cmd_check(args) -> int:
    roles = resolve_roles(args.role)
    print(f"역할: {', '.join(roles)}   OS: {current_os()}")
    bad = 0
    for tool in load_tools(roles):
        st = check_tool(tool)
        print(describe(tool, st))
        bad += st.state != "ok"
    print("모두 준비됨" if not bad else f"준비 안 된 도구 {bad}개. `python tool/devenv.py install` 로 설치 계획을 본다.")
    gaps = coverage_gaps(roles)
    if gaps:
        print("\ntool/requirements.toml 에 반영되지 않은 프로젝트")
        for gap in gaps:
            print(f"  - {gap}")
    return 1 if bad or gaps else 0


def cmd_install(args) -> int:
    roles = resolve_roles(args.role)
    tools = load_tools(roles)
    todo = [(t, s) for t in tools if (s := check_tool(t)).state != "ok"]
    if not todo:
        print("설치할 것이 없습니다.")
        return 0

    print(f"역할: {', '.join(roles)}   OS: {current_os()}")
    for tool, st in todo:
        cmd = install_command(tool, st)
        how = " ".join(cmd) if cmd else f"수동: {tool.install.get('manual', '설치 방법 없음')}"
        print(describe(tool, st))
        print(f"         → {how}")
    if not args.yes:
        print("\n실행하지 않았습니다. 설치하려면 --yes 를 붙입니다.")
        return 1

    ready = {t.name for t in tools} - {t.name for t, _ in todo}
    failed = []
    for tool, st in todo:
        cmd = install_command(tool, st)
        missing_deps = [r for r in tool.requires if r not in ready]
        if not cmd or missing_deps:
            reason = f"먼저 필요: {', '.join(missing_deps)}" if missing_deps else "수동 설치"
            failed.append((tool, reason))
            continue
        print(f"\n$ {' '.join(cmd)}")
        exe = shutil.which(cmd[0]) or cmd[0]
        rc = subprocess.run([exe, *cmd[1:]]).returncode
        refresh_path()
        after = check_tool(tool)
        if after.state == "ok":
            ready.add(tool.name)
        else:
            failed.append((tool, f"설치 명령 종료 코드 {rc}, 확인 결과 {LABEL[after.state]}"))

    print("\n결과")
    for tool in tools:
        print(describe(tool, check_tool(tool)))
    for tool, reason in failed:
        print(f"  ! {tool.name}: {reason}")
        if tool.install.get("manual"):
            print(f"    {tool.install['manual']}")
    notes = [t for t, _ in todo if t.note]
    if notes:
        print("\n설치 뒤 할 일")
        for tool in notes:
            print(f"  - {tool.name}: {tool.note}")
    return 1 if failed else 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command", required=True)
    sub.add_parser("whoami", help="README.md 담당 표에서 내 역할 찾기").set_defaults(func=cmd_whoami)
    for name, func, help_ in (("check", cmd_check, "필요한 도구 점검"),
                              ("install", cmd_install, "없는 도구 설치")):
        p = sub.add_parser(name, help=help_)
        p.add_argument("--role", help="backend, mobile, desktop (쉼표로 여러 개)")
        if name == "install":
            p.add_argument("--yes", action="store_true", help="설치 명령을 실제로 실행")
        p.set_defaults(func=func)
    args = parser.parse_args()
    return args.func(args)


if __name__ == "__main__":
    sys.exit(main())
