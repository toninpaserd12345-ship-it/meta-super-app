"""Default is offline. Use --live only for one explicitly authorized login."""
import getpass
import json
import os
from pathlib import Path
import re
import resource
import shutil
import subprocess
import sys
import tempfile
import warnings


def main():
    if sys.argv[1:] not in ([], ["--live"]):
        return 2
    live = bool(sys.argv[1:])
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    root = Path(__file__).resolve().parents[1]
    src = root / "frontend"
    env = {"PATH": os.environ["PATH"], "HOME": os.environ["HOME"],
           "NUXT_TELEMETRY_DISABLED": "1", "NITRO_PRESET": "node-server",
           "NUXT_API_BASE_URL": "http://127.0.0.1:1"}
    with tempfile.TemporaryDirectory(dir="/tmp", prefix="packdee-once-") as tmp:
        work = Path(tmp)
        for name in "app.vue assets components composables config layouts middleware nuxt.config.ts package.json pages plugins server tsconfig.json types".split():
            source = src / name
            (shutil.copytree if source.is_dir() else shutil.copyfile)(source, work / name)
        (work / "node_modules").symlink_to(src / "node_modules")
        for cmd, cwd in [(["go", "build", "-o", str(work / "check"), "./cmd/anousith-check"], root / "backend"),
                         (["npm", "run", "build"], work)]:
            subprocess.run(cmd, cwd=cwd, check=True, env=env, stdin=subprocess.DEVNULL,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=240)
        if live:
            if sys.stdin.isatty():
                warnings.simplefilter("error", getpass.GetPassWarning)
                phone = getpass.getpass("Anousith phone (hidden) ")
                password = getpass.getpass("Anousith password (hidden) ")
            else:
                phone = sys.stdin.readline(128).rstrip("\r\n")
                password = sys.stdin.readline(1024).rstrip("\r\n")
        else:
            phone, password = "02000000000", "fixture-only"
        phone = re.sub(r"[ ()-]", "", phone.strip())
        if not re.fullmatch(r"\+?[0-9]{7,15}", phone) or not password.strip() or len(password.encode()) > 512:
            return 2
        data = json.dumps(dict(username=phone, password=password)).encode()
        return subprocess.run([str(work / "check"), *sys.argv[1:]], cwd=work, input=data,
                              stderr=subprocess.DEVNULL, env={"PATH": env["PATH"]}).returncode


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (Exception, KeyboardInterrupt):
        sys.exit(2)
