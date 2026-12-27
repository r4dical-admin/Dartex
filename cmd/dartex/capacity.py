#!/usr/bin/env python3
"""Dartex capacity report. Run without arguments to print a JSON file to stdout."""
import argparse
import datetime
import getpass
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys
import urllib.parse
import urllib.request

SOURCE = "__SOURCE_ID__"
FOLLOW_UP = __CHECK_MEMORY__
DIRECT = __DIRECT__
HOME = Path.home() / ".local" / "share" / "dartex" / SOURCE
CONFIG = HOME / "report.json"
SCRIPT = HOME / "capacity.py"
MARK = " # dartex-" + SOURCE


def status(free, total):
    ratio = free / total
    return "critical" if ratio < 0.05 else "low" if ratio < 0.15 else "ok"


def memory_status():
    if sys.platform == "darwin":
        raw = subprocess.check_output(["/usr/bin/vm_stat"], text=True)
        pages = {name: int(count) for name, count in re.findall(r"^(Pages [^:]+):\s+(\d+)", raw, re.M)}
        page_size = int(re.search(r"page size of (\d+)", raw).group(1))
        total = int(subprocess.check_output(["/usr/sbin/sysctl", "-n", "hw.memsize"]))
        available = (pages["Pages free"] + pages["Pages inactive"]) * page_size
        return status(available, total)
    if sys.platform.startswith("linux"):
        memory = dict(line.split()[:2] for line in Path("/proc/meminfo").read_text().splitlines())
        return status(int(memory["MemAvailable:"]), int(memory["MemTotal:"]))
    sys.exit("Memory follow-up requires Linux or macOS.")


def collect():
    disk = shutil.disk_usage("/")
    result = dict(ID=SOURCE, At=datetime.datetime.now(datetime.timezone.utc).isoformat(),
                  Disk=status(disk.free, disk.total))
    if FOLLOW_UP:
        result["Memory"] = memory_status()
    return json.dumps(result)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def send(url, token):
    parsed = urllib.parse.urlsplit(url)
    if (parsed.scheme != "https" or not parsed.hostname or parsed.username is not None
            or parsed.path != "/api/report" or parsed.query or parsed.fragment):
        sys.exit("Enter your HTTPS Dartex address ending in /api/report.")
    if not re.fullmatch("[a-f0-9]{64}", token):
        sys.exit("Invalid reporting token.")
    request = urllib.request.Request(url, collect().encode(), headers={
        "Authorization": "Bearer " + token, "Content-Type": "application/json"})
    with urllib.request.build_opener(NoRedirect).open(request, timeout=15) as response:
        if response.status != 200 or response.read(32).strip() != b"true":
            sys.exit("Report rejected.")


def change_schedule(remove):
    current = subprocess.run(["crontab", "-l"], text=True, capture_output=True,
                             env=dict(os.environ, LC_ALL="C"))
    if current.returncode and (current.returncode != 1 or "no crontab for" not in current.stderr):
        sys.exit("Unable to read crontab. Existing jobs are unchanged.")
    lines = [line for line in current.stdout.splitlines() if not line.endswith(MARK)]
    if not remove:
        command = shlex.join([sys.executable, str(SCRIPT), "--send"])
        if any(c in command for c in "%\r\n"):
            sys.exit("Unsupported install path.")
        entry = "17 * * * * " + command + MARK
        print("Install an hourly disk check in this user's crontab and send a first report?")
        print(entry)
        print("Reporting token stored locally in", CONFIG)
        url = input("Dartex HTTPS report URL: ").strip()
        token = getpass.getpass("Host reporting token: ").strip()
        if input("Type install to continue: ") != "install":
            sys.exit("Canceled.")
        send(url, token)
        os.umask(0o077)
        HOME.mkdir(parents=True, exist_ok=True, mode=0o700)
        HOME.chmod(0o700)
        SCRIPT.write_bytes(Path(__file__).read_bytes())
        CONFIG.write_text(json.dumps(dict(url=url, token=token)))
        CONFIG.chmod(0o600)
        lines.append(entry)
    subprocess.run(["crontab", "-"], input="".join(line + "\n" for line in lines),
                   text=True, check=True)
    if remove:
        CONFIG.unlink(missing_ok=True)
        SCRIPT.unlink(missing_ok=True)
        print("Removed the local job. Revoke its token in Dartex.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    if DIRECT:
        parser.add_argument("action", nargs="?", choices=["install", "remove"])
        parser.add_argument("--send", action="store_true")
    args = parser.parse_args()
    if DIRECT and args.send:
        send(**json.loads(CONFIG.read_text()))
    elif DIRECT and args.action:
        change_schedule(args.action == "remove")
    else:
        print(collect())
