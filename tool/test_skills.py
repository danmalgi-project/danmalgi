"""Codex용 skill 본문과 Claude Code용 안내 파일이 어긋나지 않는지 확인한다.

실행: python -m unittest discover -s tool
"""

import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
AGENTS = ROOT / ".agents" / "skills"
CLAUDE = ROOT / ".claude" / "skills"


def frontmatter(path: Path) -> dict[str, str]:
    lines = path.read_text(encoding="utf-8").splitlines()
    assert lines[0] == "---", path
    end = lines.index("---", 1)
    return dict(line.split(": ", 1) for line in lines[1:end])


class SkillMirrorTest(unittest.TestCase):
    def test_every_skill_has_a_claude_pointer_with_the_same_frontmatter(self):
        names = sorted(p.parent.name for p in AGENTS.glob("*/SKILL.md"))
        self.assertTrue(names)
        self.assertEqual(sorted(p.parent.name for p in CLAUDE.glob("*/SKILL.md")), names)
        for name in names:
            source, pointer = AGENTS / name / "SKILL.md", CLAUDE / name / "SKILL.md"
            self.assertEqual(frontmatter(pointer), frontmatter(source), name)
            self.assertEqual(frontmatter(source)["name"], name)
            self.assertIn(f".agents/skills/{name}/SKILL.md", pointer.read_text(encoding="utf-8"))


if __name__ == "__main__":
    unittest.main()
