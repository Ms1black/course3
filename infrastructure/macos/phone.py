"""Manage the existing Y phone installation under the logged-in macOS user."""
import argparse
import os
from pathlib import Path
import plistlib
import signal
import subprocess
import time

ROOT = Path(__file__).resolve().parents[2]
STATE = ROOT / "data/local-preview"
PHONE = ROOT / "data/iphone-test"
HOST = "MacBook-Air-Osmuska.local"
DOMAIN = f"gui/{os.getuid()}"
AGENTS = Path.home() / "Library/LaunchAgents"
API = ROOT / "apps/api/api"


def pg_bin():
    version = (STATE / "db/PG_VERSION").read_text().strip()
    for prefix in ("/opt/homebrew", "/usr/local"):
        path = Path(prefix) / "opt" / ("postgresql@" + version) / "bin"
        if (path / "postgres").is_file():
            return path
    raise SystemExit("Требуется Homebrew PostgreSQL версии " + version)


def run_database():
    pg = pg_bin()
    db = str(STATE / "db")
    # Adopt the existing cluster on its next stop without interrupting other clients.
    while subprocess.run([pg / "pg_ctl", "status", "-D", db], stdout=subprocess.DEVNULL).returncode == 0:
        time.sleep(5)
    os.execv(pg / "postgres", ["postgres", "-D", db, "-k", str(STATE), "-p", "55452", "-h", ""])


def run_api(laptop=False):
    env = dict(os.environ, HTTP_ADDR=":9443", LOCAL_PORT_ONLY="false",
               DATABASE_URL=f"host='{STATE}' port=55452 user=y dbname=postgres sslmode=disable",
               FILES_DIR=str(STATE / "documents"), WEB_ORIGIN=f"https://{HOST}:9443",
               TLS_CERT_FILE=str(PHONE / "server.pem"), TLS_KEY_FILE=str(PHONE / "server.key"))
    if laptop:
        env.update(HTTP_ADDR="127.0.0.1:8080", WEB_ORIGIN="https://localhost:8443",
                   TLS_CERT_FILE="", TLS_KEY_FILE="", LOCAL_PORT_ONLY="false")
    config = ROOT / "infrastructure/.env"
    if config.exists():
        for line in config.read_text().splitlines():
            key, _, value = line.partition("=")
            if key in ("GIGACHAT_AUTH_KEY", "GIGACHAT_SCOPE", "GIGACHAT_MODEL", "REQUEST_TIMEOUT"):
                env[key] = value.strip().strip('"').strip("'")
    os.chdir(ROOT)
    os.execve(API, [str(API)], env)


def label(role):
    return "ru.course3.yplanner.phone." + role


def loaded(role):
    return subprocess.run(["launchctl", "print", DOMAIN + "/" + label(role)],
                          stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0


def install():
    pg_bin()
    for path in (API, PHONE / "server.pem", PHONE / "server.key", PHONE / "root.pem"):
        if not path.is_file():
            raise SystemExit("Отсутствует " + str(path))
    AGENTS.mkdir(parents=True, exist_ok=True)
    for role in ("database", "api"):
        plist = AGENTS / (label(role) + ".plist")
        payload = dict(Label=label(role), ProgramArguments=["/usr/bin/python3", str(Path(__file__).resolve()), "run-" + role],
                       RunAtLoad=True, KeepAlive=True, ThrottleInterval=10, WorkingDirectory=str(ROOT),
                       EnvironmentVariables={"PATH": "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"},
                       StandardOutPath=str(PHONE / (role + ".launch.log")), StandardErrorPath=str(PHONE / (role + ".launch.log")))
        content = plistlib.dumps(payload)
        if loaded(role) and plist.exists() and plist.read_bytes() == content:
            continue
        if loaded(role):
            subprocess.run(["launchctl", "bootout", DOMAIN + "/" + label(role)], check=True)
        if role == "api":
            pid = subprocess.run(["lsof", "-nP", "-t", "-iTCP:9443", "-sTCP:LISTEN"], capture_output=True, text=True).stdout.strip()
            if pid:
                if not pid.isdigit() or subprocess.check_output(["ps", "-p", pid, "-o", "comm="], text=True).strip() != str(API):
                    raise SystemExit("Порт 9443 занят другим процессом.")
                os.kill(int(pid), signal.SIGTERM)
        temp = plist.with_suffix(".tmp")
        temp.write_bytes(content)
        temp.replace(plist)
        subprocess.run(["launchctl", "bootstrap", DOMAIN, str(plist)], check=True)


def status():
    for role in ("database", "api"):
        print(label(role), "зарегистрирован" if loaded(role) else "не зарегистрирован", flush=True)
    subprocess.run(["curl", "--noproxy", "*", "--fail", "--silent", "--show-error", "--max-time", "5",
                    "--cacert", str(PHONE / "root.pem"), f"https://{HOST}:9443/readyz"], check=True)


if __name__ == "__main__":
    os.umask(0o077)
    actions = {"install": install, "status": status, "run-api": run_api, "run-laptop-api": lambda: run_api(laptop=True), "run-database": run_database}
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=actions)
    actions[parser.parse_args().action]()
