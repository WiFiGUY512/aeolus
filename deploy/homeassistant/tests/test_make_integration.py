"""The integration's own repository, as make-integration.sh makes it (0468)."""

import json
from pathlib import Path
import shutil
import subprocess

import pytest

HERE = Path(__file__).parent.parent
LICENCES = [HERE.parent.parent / "LICENSE", HERE.parent.parent / "cmd/publish/LICENSE"]


@pytest.mark.skipif(
    shutil.which("sh") is None or not any(p.is_file() for p in LICENCES), reason="needs sh and the whole tree"
)
def test_the_marketplace_takes_it(tmp_path: Path) -> None:
    """One integration, no app, its version stamped and no placeholder left."""
    out = tmp_path / "repo"

    def make(*args: str) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["sh", str(HERE / "make-integration.sh"), *args], capture_output=True, text=True, check=False
        )

    done = make("--version", "v1.2.3", "--out", str(out))
    assert done.returncode == 0, done.stderr
    assert [p.name for p in (out / "custom_components").iterdir()] == ["aeolus_wifi_manager"]
    manifest = json.loads((out / "custom_components/aeolus_wifi_manager/manifest.json").read_text())
    assert (manifest["domain"], manifest["version"]) == ("aeolus_wifi_manager", "1.2.3")
    # The Marketplace's reviewers want the links people are shown to be this
    # repository's own, not the manager's.
    url = "https://github.com/WiFiGUY512/aeolus-homeassistant-integration"
    assert (manifest["documentation"], manifest["issue_tracker"]) == (url, f"{url}/issues")
    assert (out / "custom_components/aeolus_wifi_manager/brand/icon.png").is_file()
    assert json.loads((out / "hacs.json").read_text())["name"]
    for name in ("README.md", "LICENSE", ".github/workflows/validate.yml"):
        assert (out / name).is_file()
    # What makes a repository an app's, and the Marketplace refuse it.
    assert not list(out.glob("repository.*")) and not list(out.rglob("config.yaml"))
    page = (out / "README.md").read_text(encoding="utf-8")
    assert "@REPO" not in page
    # A person who finds this in the Marketplace has no manager yet: the app is
    # offered, by its button, before the integration that needs it.
    app = "supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2FWiFiGUY512%2Faeolus-homeassistant)"
    assert 0 < page.index(app) < page.index("redirect/marketplace_repository/")
    for blueprint in out.glob("blueprints/automation/aeolus/*.yaml"):
        assert "aeolus-homeassistant-integration/blob/main/blueprints" in blueprint.read_text(encoding="utf-8")

    assert make("--version", "v1.2.3", "--out", str(out)).returncode != 0  # not empty
    assert make("--version", "main", "--out", str(tmp_path / "other")).returncode != 0
