"""Run the downloaded installer with a temporary home and fake system boundaries."""
import contextlib
import io
import json
import os
from pathlib import Path
import runpy
import subprocess
import sys
from tempfile import TemporaryDirectory
from unittest.mock import patch

script = sys.argv[1]
existing = "0 7 * * * echo existing\n"
crontab = existing
reports = []
token = "a" * 64
url = "https://dartex.invalid/api/report"


def cron(args, **kwargs):
    global crontab
    assert args in (["crontab", "-l"], ["crontab", "-"])
    if args[-1] == "-":
        crontab = kwargs["input"]
    return subprocess.CompletedProcess(args, 0, stdout=crontab, stderr="")


class Transport:
    def open(self, request, timeout):
        assert request.full_url == url
        assert request.headers["Authorization"] == "Bearer " + token
        body = json.loads(request.data)
        assert sorted(body) == ["At", "Disk", "ID"]
        reports.append(body)
        response = io.BytesIO(b"true")
        response.status = 200
        return response


def invoke(file, mode):
    with patch.object(sys, "argv", [str(file), mode]), patch("builtins.input", side_effect=[url, "install"]):
        runpy.run_path(str(file), run_name="__main__")


with TemporaryDirectory() as folder, patch.dict(os.environ, HOME=folder), \
     patch("subprocess.run", side_effect=cron), patch("getpass.getpass", return_value=token), \
     patch("urllib.request.build_opener", return_value=Transport()), contextlib.redirect_stdout(io.StringIO()):
    invoke(script, "install")
    invoke(script, "install")
    assert crontab.startswith(existing) and crontab.count("# dartex-") == 1
    assert token not in crontab
    home = Path(folder) / ".local" / "share" / "dartex" / reports[0]["ID"]
    assert (home / "report.json").stat().st_mode & 0o777 == 0o600
    invoke(home / "capacity.py", "--send")
    assert len(reports) == 3
    invoke(script, "remove")
    assert crontab == existing and not list(home.iterdir())
