"""Run and validate the offline Windows encoder replay, or summarize saved samples."""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import platform
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]


def run(*args):
    return subprocess.check_output(args, cwd=ROOT, text=True, encoding="utf-8",
                                   env={**os.environ, "AGENTRELAY_CURSOR_REPLAY": "1"}).strip()


def collect():
    if sys.platform != "win32":
        raise SystemExit("The replay uses the production Windows JPEG path. Use --read elsewhere.")
    log = run("go", "test", "-count=1", "-v", "-run", "^TestCursorReplay$", "./internal/desktop")
    rows = [json.loads(line.split("REPLAY ", 1)[1]) for line in log.splitlines() if "REPLAY " in line]
    sources = ["internal/desktop/" + f for f in
               ("interaction_windows_test.go", "capture_windows.go", "desktop.go", "tiles.go")]
    sources.extend(["scripts/cursor_replay.py", "internal/controller/desktop_timing.go",
                    "internal/protocol/messages.go", "go.mod", "go.sum"])
    return {"base": run("git", "rev-parse", "HEAD"), "go": run("go", "version"),
            "os": platform.platform(), "cpu": platform.processor(),
            "sha256_lf": {f: hashlib.sha256((ROOT / f).read_bytes().replace(b"\r\n", b"\n")).hexdigest()
                          for f in sources},
            "width": 1280, "height": 720, "quality": 70, "warmup": 10,
            "samples_per_round": 100, "rounds": 3, "scenes": ["stationary", "cursor", "mixed", "hover"],
            "scope": "post-scale differencing + JPEG, synthetic pixels; modeled local WS delivery",
            "runs": rows}


def summarize(data):
    n = data["samples_per_round"]
    rounds = data.get("rounds", 3)
    scenes = data.get("scenes", ["stationary", "cursor", "mixed"])
    groups = {}
    fields = ["jpeg_bytes", "post_scale_ns"]
    if "scenes" in data:
        fields += ["metadata_bytes", "ws_headers"]
    for r in data["runs"]:
        key = (r["scene"], r["embedded"], r["round"])
        if key in groups or any(len(r[k]) != n or min(r[k]) < 0 for k in fields):
            raise ValueError(f"Invalid or incomplete samples for {key}")
        groups[key] = r
    if len(groups) != len(scenes) * 2 * rounds:
        raise ValueError("Incomplete or unexpected runs")
    print("Offline post-scale only (not end-to-end). Bytes per", n, "frames.")
    print("scene        embedded     JPEG       JSON   WS header    modeled total    round P50/P95 us")
    for scene in scenes:
        for embedded in (True, False):
            rows = [groups[scene, embedded, i] for i in range(1, rounds + 1)]
            totals = [[sum(r[k]) for k in fields if k != "post_scale_ns"] for r in rows]
            if any(t != totals[0] for t in totals):
                raise ValueError("Non-deterministic byte totals")
            sizes = totals[0]
            stats = []
            for r in rows:
                times = sorted(r["post_scale_ns"])
                stats.append(tuple(times[math.ceil(n * q) - 1] / 1000 for q in (.50, .95)))
            detail = "  ".join(f"{a:.1f}/{b:.1f}" for a, b in stats)
            overhead = (f"{sizes[1]:10,}{sizes[2]:10,}{sum(sizes):16,}" if len(sizes) == 3
                        else "             unavailable            ")
            print(f"{scene:12}{str(embedded):8}{sizes[0]:10,}{overhead}   {detail}")
    print("Validated", len(groups) * n, "samples. Failed/skipped: 0 (incomplete runs abort).")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--read", type=Path)
    mode.add_argument("--save", type=Path)
    args = parser.parse_args()
    result = json.loads(args.read.read_text(encoding="utf-8")) if args.read else collect()
    summarize(result)
    if args.save:
        args.save.parent.mkdir(parents=True, exist_ok=True)
        args.save.write_text(json.dumps(result, ensure_ascii=False, separators=(",", ":")) + "\n",
                             encoding="utf-8")
