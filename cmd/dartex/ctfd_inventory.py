#!/usr/bin/env python3
"""Report the local CTFd application's account roster and its Podman hosts."""

import argparse
import getpass
import http.cookiejar
import json
import subprocess
import urllib.parse
import urllib.request
from email.utils import parsedate_to_datetime
from html.parser import HTMLParser

SOURCE = "__SOURCE_ID__"
CONTAINERS = {"ctfd-web": "ctfd-web", "ctfd-db": "ctfd-db", "ctfd-cache": "ctfd-cache"}


class LoginForm(HTMLParser):
    nonce = None

    def handle_starttag(self, tag, attrs):
        fields = dict(attrs)
        if tag == "input" and fields.get("name") == "nonce":
            self.nonce = fields.get("value")


def read_accounts(url, username):
    client = urllib.request.build_opener(
        urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar())
    )
    with client.open(url + "/login", timeout=10) as response:
        form = LoginForm()
        form.feed(response.read().decode())

    if not form.nonce:
        raise ValueError("Could not find the CTFd sign-in form.")

    secret = subprocess.run(
        ["podman", "secret", "inspect", "--showsecret", "--format", "{{.SecretData}}",
         "ctfd-lab-admin-password"],
        capture_output=True, text=True, check=False,
    )
    password = secret.stdout.strip() if secret.returncode == 0 else getpass.getpass(
        "CTFd administrator password: "
    )
    fields = urllib.parse.urlencode({"name": username, "password": password, "nonce": form.nonce})
    with client.open(url + "/login", fields.encode(), timeout=12) as response:
        if urllib.parse.urlparse(response.url).path == "/login":
            raise ValueError("CTFd rejected the administrator sign-in.")

    roster = []
    page = 1
    while True:
        query = urllib.parse.urlencode({"view": "admin", "page": page})
        with client.open(url + "/api/v1/users?" + query, timeout=10) as response:
            listing = json.load(response)
        if len(roster) + len(listing["data"]) > 256:
            raise ValueError("The roster exceeds the supported 256 accounts.")
        for user in listing["data"]:
            user_id = int(user["id"])
            # The list includes hidden accounts for admins, but uses public fields.
            with client.open(url + f"/api/v1/users/{user_id}", timeout=10) as response:
                details = json.load(response)["data"]
            roster.append({
                "ID": str(user_id),
                "Name": details["name"],
                "Role": details["type"],
                "Disabled": bool(details["banned"]),
            })
        pagination = (listing.get("meta") or {}).get("pagination", {})
        if page >= pagination.get("pages", 1):
            return roster
        page += 1


def read_containers():
    results = []
    template = "{{json .Name}} {{json .Config.Image}} {{json .State.Status}}"
    for name, probe in CONTAINERS.items():
        inspect = subprocess.run(
            ["podman", "inspect", "--type", "container", "--format", template, name],
            check=True, capture_output=True, text=True,
        )
        # Container names and OCI image references cannot contain spaces.
        container, image, status = (json.loads(value) for value in inspect.stdout.split())
        observed_state = status if status in {"running", "paused"} else "stopped"
        results.append({
            "Name": container,
            "Image": image,
            "Status": observed_state,
            "Service": probe,
        })
    return results


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--admin", default="admin", help="CTFd administrator username")
    parser.add_argument("--ctfd-port", type=int, default=8000)
    parser.add_argument("--dartex-port", type=int, default=8740)
    args = parser.parse_args()

    inventory = {
        "Hosts": read_containers(),
        "Users": read_accounts(f"http://127.0.0.1:{args.ctfd_port}", args.admin),
        "UserService": "ctfd-web",
    }
    with urllib.request.urlopen(f"http://127.0.0.1:{args.dartex_port}/api/health", timeout=10) as response:
        observed = parsedate_to_datetime(response.headers["Date"]).isoformat()
    print(json.dumps({"ID": SOURCE, "At": observed, "Inventory": inventory}, indent=2))


if __name__ == "__main__":
    main()
