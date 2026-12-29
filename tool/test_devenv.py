"""tool/devenv.py 테스트. 실행: python -m unittest discover -s tool"""

import re
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import devenv  # noqa: E402


class OwnersTest(unittest.TestCase):
    def test_readme_owner_table_gives_one_owner_per_role(self):
        owners = devenv.read_owners()
        self.assertEqual(sorted(o.role for o in owners), sorted(devenv.ROLES))
        for o in owners:
            self.assertTrue(o.name and o.login, o)

    def test_role_comes_from_owner_found_by_github_login(self):
        owner = devenv.read_owners()[0]
        with mock.patch.object(devenv, "run_text", return_value=owner.login.upper() + "\n"):
            self.assertEqual(devenv.resolve_roles(None), [owner.role])

    def test_explicit_roles_are_validated(self):
        self.assertEqual(devenv.resolve_roles("mobile,desktop"), ["mobile", "desktop"])
        with self.assertRaises(SystemExit):
            devenv.resolve_roles("frontend")


class RequirementsTest(unittest.TestCase):
    def test_backend_versions_are_read_from_files_that_exist(self):
        # mobile/, desktop/ 파일은 앱을 옮기기 전에는 없을 수 있다. backend 파일은 항상 있어야 한다.
        for tool in devenv.load_tools(list(devenv.ROLES)):
            src = tool.version_from
            if src and src["file"].startswith("backend/"):
                files = list(devenv.ROOT.glob(src["file"]))
                self.assertTrue(files, tool.name)
                for path in files:
                    self.assertRegex(path.read_text(encoding="utf-8"), re.compile(src["regex"], re.M), path)

    def test_highest_version_among_matching_files_is_required(self):
        with tempfile.TemporaryDirectory() as tmp:
            for name, version in (("a", "1.24.3"), ("b", "1.25.0"), ("c/d", "1.9")):
                (Path(tmp) / name).mkdir(parents=True)
                (Path(tmp) / name / "go.mod").write_text(f"module x\n\ngo {version}\n", encoding="utf-8")
            tool = devenv.Tool(name="go", roles=["backend"], version="1.0",
                               version_from={"file": "**/go.mod", "regex": r"^go (\S+)"})
            with mock.patch.object(devenv, "ROOT", Path(tmp)):
                self.assertEqual(tool.required_version(), "1.25.0")
            tool.version_from["file"] = "none/**/go.mod"
            with mock.patch.object(devenv, "ROOT", Path(tmp)):
                self.assertEqual(tool.required_version(), "1.0")

    def test_every_tool_has_an_install_path_on_every_os(self):
        for osname in ("windows", "macos", "linux"):
            with mock.patch.object(devenv, "current_os", return_value=osname):
                for tool in devenv.load_tools(list(devenv.ROLES)):
                    st = devenv.Status("missing", None, tool.required_version())
                    has_cmd = devenv.install_command(tool, st) is not None
                    self.assertTrue(has_cmd or "manual" in tool.install, f"{osname}: {tool.name}")


class CoverageTest(unittest.TestCase):
    def gaps(self, files, roles=None):
        with mock.patch.object(devenv, "project_files", return_value=files):
            return devenv.coverage_gaps(roles)

    def test_every_project_in_the_repository_is_covered(self):
        self.assertEqual(devenv.coverage_gaps(), [])

    def test_known_projects_are_covered(self):
        self.assertEqual(self.gaps(["backend/new/go.mod", "backend/new/Dockerfile", "mobile/pubspec.yaml",
                                    "mobile/android/app/build.gradle.kts", "mobile/ios/Podfile",
                                    "desktop/package.json", "README.md", "mobile/lib/main.dart"]), [])

    def test_new_kind_of_project_is_reported(self):
        gaps = self.gaps(["desktop/src-tauri/Cargo.toml"])
        self.assertEqual(len(gaps), 1)
        self.assertIn("desktop/src-tauri/Cargo.toml", gaps[0])

    def test_tool_missing_from_the_project_role_is_reported(self):
        gaps = self.gaps(["mobile/tools/go.mod"])
        self.assertEqual(len(gaps), 1)
        self.assertIn("[tool.go]", gaps[0])

    def test_only_selected_roles_are_checked(self):
        self.assertEqual(self.gaps(["desktop/Cargo.toml"], roles=["backend"]), [])
        self.assertEqual(len(self.gaps(["desktop/Cargo.toml"], roles=["desktop"])), 1)


class StatusTest(unittest.TestCase):
    def tool(self, **kw):
        return devenv.Tool(name="x", roles=["common"], command=["x", "--version"],
                           version_regex=r"x (\S+)", **kw)

    def check(self, tool, output):
        with mock.patch.object(devenv.shutil, "which", return_value="x"), \
             mock.patch.object(devenv, "run_text", return_value=output):
            return devenv.check_tool(tool).state

    def test_minimum_version(self):
        self.assertEqual(self.check(self.tool(version="1.24"), "x 1.26.1"), "ok")
        self.assertEqual(self.check(self.tool(version="1.24.3"), "x 1.24.1"), "outdated")

    def test_exact_version(self):
        self.assertEqual(self.check(self.tool(version="1.6.1", exact=True), "x 1.6.1"), "ok")
        self.assertEqual(self.check(self.tool(version="1.6.1", exact=True), "x 1.7.0"), "mismatch")

    def test_missing_executable(self):
        with mock.patch.object(devenv.shutil, "which", return_value=None):
            self.assertEqual(devenv.check_tool(self.tool()).state, "missing")

    def test_cmd_install_pins_required_version(self):
        tool = self.tool(install={"cmd": ["go", "install", "pkg@v{version}"]})
        with mock.patch.object(devenv, "current_os", return_value="windows"):
            cmd = devenv.install_command(tool, devenv.Status("mismatch", "1.0.0", "1.6.1"))
        self.assertEqual(cmd, ["go", "install", "pkg@v1.6.1"])


if __name__ == "__main__":
    unittest.main()
