"""The console links to the fork, not to MinIO Inc. (fork note 36).

Checks the sources, not the network:
- no MinIO Inc. host (min.io, min.dev and their subdomains) in the UI
  sources, the Go sources or the systemd unit, except the few listed in
  ALLOWED with the reason;
- helpTopics.json: documentation links go to aursu.github.io (or a listed
  third-party page), blog links only to a post on www.min.io/blog, video
  links only to YouTube; no card has an image (the console's CSP blocks
  them, and the browser should not fetch from third parties); no SUBNET
  topic is left;
- every help key a screen sets with a literal setHelpName("...") exists.

Run from the repository root:
    python3 -I -m unittest discover -s fork/test -v
"""

import json
import re
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
HELP = "web-app/src/screens/Console/helpTopics.json"
VENDOR_URL = re.compile(r"https?://(?:[a-z0-9-]+\.)*min\.(?:io|dev)\b[^\s\"'`<>)]*", re.I)
SCANNED = ["web-app/src", "*.go", "systemd"]

# (path, URL prefix): MinIO Inc. URLs that stay, and why.
ALLOWED = [
    # The OpenAPI security scheme needs URLs; nothing calls them.
    ("swagger.yml", "http://min.io"),
    ("api/embedded_spec.go", "http://min.io"),
    # Test data: a replication target that is never contacted.
    ("integration/user_api_bucket_test.go", "https://play.min.io"),
    # Live posts of the help menu's Blog tab (D50, checked 2026-12-22).
    (HELP, "https://www.min.io/blog/"),
]
DOCS_HOSTS = ("https://aursu.github.io/minio/", "https://etcd.io/", "https://www.gnu.org/")
SUBNET_KEYS = {"call_home", "register", "marketplace", "health_info", "inspect", "performance", "profile"}


def git_files(*pathspecs):
    out = subprocess.run(
        ["git", "ls-files", "--", *pathspecs, ":!web-app/build"],
        cwd=ROOT, capture_output=True, text=True, check=True).stdout
    return [p for p in out.splitlines() if p]


class VendorLinksTest(unittest.TestCase):
    def test_no_minio_inc_hosts(self):
        found = []
        files = git_files(*SCANNED) + ["swagger.yml"]
        for path in files:
            text = (ROOT / path).read_text(errors="replace")
            for url in VENDOR_URL.findall(text):
                if not any(path == p and url.startswith(prefix) for p, prefix in ALLOWED):
                    found.append(f"{path}: {url}")
        self.assertEqual(found, [])

    def test_help_topics_links(self):
        topics = json.loads((ROOT / HELP).read_text())
        self.assertEqual(SUBNET_KEYS & set(topics), set())
        bad = []
        for key, topic in topics.items():
            for tab, links in topic.items():
                bad += [f"{key} {tab} image {link['img']}" for link in links["links"] if "img" in link]
            for link in topic["docs"]["links"]:
                if not link["url"].startswith(DOCS_HOSTS) or "subnet" in link["url"].lower():
                    bad.append(f"{key} docs {link['url']}")
            for link in topic["blog"]["links"]:
                if not re.fullmatch(r"https://www\.min\.io/blog/[a-z0-9-]+/?", link["url"]):
                    bad.append(f"{key} blog {link['url']}")
            for link in topic["video"]["links"]:
                if not link["url"].startswith("https://www.youtube.com/watch?v="):
                    bad.append(f"{key} video {link['url']}")
        self.assertEqual(bad, [])

    def test_help_keys_exist(self):
        topics = json.loads((ROOT / HELP).read_text())
        keys = set()
        for path in git_files("web-app/src/*.tsx", "web-app/src/*.ts"):
            keys |= set(re.findall(r'setHelpName\(\s*"([^"]+)"', (ROOT / path).read_text()))
        self.assertGreater(len(keys), 40)  # the scan found the screens
        # The developers' components screen shows the general "help" topic.
        self.assertEqual(sorted(keys - set(topics) - {"components"}), [])


if __name__ == "__main__":
    unittest.main()
