#!/usr/bin/env python3
"""Summarise every plan the suite ran, and save its HTML export.

Runs in the runner container after run-test-plan.py. Reads the suite's API (dev mode, no token):
per plan and module the latest instance's status and result, and the count of log entries per
result (SUCCESS, WARNING, FAILURE, REVIEW). Writes summary.txt and summary.json and one
<plan>-<id>.html.zip per plan into the directory given, and prints the summary.
"""

import json
import pathlib
import ssl
import sys
import urllib.request

API = "https://localhost.emobix.co.uk:8443/api/"
TLS = ssl.create_default_context()
TLS.check_hostname = False
TLS.verify_mode = ssl.CERT_NONE


def get(path, raw=False):
    with urllib.request.urlopen(API + path, context=TLS, timeout=120) as r:
        data = r.read()
    return data if raw else json.loads(data)


def main(out):
    out = pathlib.Path(out)
    out.mkdir(parents=True, exist_ok=True)
    plans = sorted(get("plan?length=1000")["data"], key=lambda p: p["started"])
    lines, report = [], []
    for plan in plans:
        variant = "".join(f"[{k}={v}]" for k, v in sorted((plan.get("variant") or {}).items()))
        lines.append(f"\n== {plan['planName']}{variant}  (plan {plan['_id']})")
        lines.append(f"   {'module':<58} {'result':<12} {'ok':>4} {'warn':>4} {'fail':>4} {'rev':>4}")
        totals = {}
        modules = []
        for m in plan["modules"]:
            name = m["testModule"]
            if not m.get("instances"):
                totals["NOT RUN"] = totals.get("NOT RUN", 0) + 1
                lines.append(f"   {name:<58} {'NOT RUN':<12}")
                modules.append({"module": name, "result": "NOT RUN"})
                continue
            tid = m["instances"][-1]
            info = get(f"info/{tid}")
            log = get(f"log/{tid}")
            count = {r: sum(1 for e in log if e.get("result") == r) for r in ("SUCCESS", "WARNING", "FAILURE", "REVIEW")}
            result = info.get("result") or info.get("status")
            totals[result] = totals.get(result, 0) + 1
            lines.append(f"   {name:<58} {result:<12} {count['SUCCESS']:>4} {count['WARNING']:>4} {count['FAILURE']:>4} {count['REVIEW']:>4}")
            notes = [{"result": e["result"], "condition": e.get("src"), "msg": e.get("msg"),
                      **({"error": e["error"]} if "error" in e else {})}
                     for e in log if e.get("result") in ("WARNING", "FAILURE", "REVIEW")]
            for n in notes:
                lines.append(f"      {n['result']:<8} {n['condition']}: {n['msg']}" + (f" ({n['error']})" if "error" in n else ""))
            modules.append({"module": name, "id": tid, "status": info.get("status"), "result": result,
                            "counts": count, "notes": notes, "url": f"https://localhost.emobix.co.uk:8443/log-detail.html?log={tid}"})
        lines.append("   totals: " + ", ".join(f"{k} {v}" for k, v in sorted(totals.items())))
        report.append({"plan": plan["planName"], "variant": plan.get("variant"), "id": plan["_id"], "totals": totals, "modules": modules})
        try:
            (out / f"{plan['planName']}-{plan['_id']}.html.zip").write_bytes(get(f"plan/exporthtml/{plan['_id']}", raw=True))
        except Exception as e:  # the summary matters more than the export
            lines.append(f"   (HTML export failed: {e})")
    text = "\n".join(lines) + "\n"
    (out / "summary.txt").write_text(text)
    (out / "summary.json").write_text(json.dumps(report, indent=2))
    print(text)


if __name__ == "__main__":
    main(sys.argv[1])
