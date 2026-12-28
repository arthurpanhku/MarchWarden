#!/usr/bin/env python3
"""Run the actual product VM and network.check in a disposable profile.

Unlike security-demo, this downloads guest tooling and contacts real public
exit/location endpoints. Evidence stays local and may contain network addresses.
"""
import argparse
import datetime
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import secrets
import signal
import subprocess
import sys
import tempfile
import time

REQUIRED_CHECKS = {
    "egress_policy", "egress_transport", "dns_transport", "guest_settings",
    "browser_settings", "filesystem_boundary", "management_boundary",
    "fail_closed", "udp_policy", "ipv6_policy", "network_posture",
}


def current_network_passed(status, now=None):
    """A saved successful report alone never establishes current authorization."""
    now = now or datetime.datetime.now(datetime.timezone.utc)
    data = status.get("data", {})
    safety = data.get("safety", {})
    gate, report = safety.get("gate") or {}, safety.get("report") or {}
    checks = report.get("checks", [])
    critical = [c for c in checks if c.get("critical")]
    try:
        # Go RFC3339Nano drops trailing zeros. Python 3.9 only accepts
        # three or six fractional digits. Truncate, never extend the lease.
        stamp = re.sub(r"\.([0-9]{1,9})(?=Z$|[+-][0-9]{2}:[0-9]{2}$)",
                       lambda m: "." + m[1][:6].ljust(6, "0"), gate["until"])
        until = datetime.datetime.fromisoformat(stamp.replace("Z", "+00:00"))
        deadline_valid = until.tzinfo is not None and until > now
    except (KeyError, ValueError, TypeError):
        deadline_valid = False
    return (
        data.get("ready") is True and data.get("vm_running") is True
        and data.get("network_open") is True and not data.get("network_paused")
        and gate.get("mode") == "open" and deadline_valid
        and bool(report.get("id")) and report.get("id") == (gate.get("report") or {}).get("id")
        and bool(report.get("run_id")) and report.get("run_id") == gate.get("run_id")
        and bool(report.get("configuration")) and report.get("configuration") == gate.get("configuration")
        and bool(report.get("policy")) and report.get("policy") == gate.get("policy")
        and len(critical) == len(REQUIRED_CHECKS)
        and {c.get("id") for c in critical} == REQUIRED_CHECKS
        and all(c.get("state") == "passed" and bool(c.get("evidence")) for c in critical)
    )


def verify_transition(previous, current, target, now=None):
    """The caller validates previous while its lease is still current."""
    if not current_network_passed(current, now):
        return False
    old = previous["data"]["safety"]["gate"]
    new = current["data"]["safety"]["gate"]
    return (old.get("security_mode") == ("block" if target == "monitor" else "monitor")
            and new.get("security_mode") == target and old.get("run_id") == new["run_id"]
            and isinstance(old.get("epoch"), int) and isinstance(new.get("epoch"), int)
            and old["epoch"] < new["epoch"]
            and old["report"]["id"] != new["report"]["id"])


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")
    path.chmod(0o600)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path, help="built CLI with embedded UI/VM assets; sign it on macOS")
    parser.add_argument("--output", type=Path, default=Path("_output/p0-acceptance"))
    parser.add_argument("--mode", choices=["monitor", "block"], default="monitor")
    parser.add_argument("--allow-domain", action="append", default=[], help="additional DNS allowlist entry")
    parser.add_argument("--live-switch", action="store_true",
                        help="cycle block and monitor without restarting the provisioned VM")
    parser.add_argument("--install-timeout", type=int, default=2100, help="seconds, including real downloads/provisioning")
    args = parser.parse_args()
    binary = args.binary.resolve()
    if not binary.is_file() or not os.access(binary, os.X_OK):
        parser.error("--binary must name an executable CLI")
    if args.install_timeout <= 0:
        parser.error("--install-timeout must be positive")
    for domain in args.allow_domain:
        if not domain or any(c.isspace() or c in "/:#" for c in domain):
            parser.error("--allow-domain must be a single domain, without rule syntax")

    args.output.mkdir(parents=True, exist_ok=True, mode=0o700)
    evidence = Path(tempfile.mkdtemp(prefix="network-", dir=str(args.output.resolve())))
    # Short paths are required for Lima's Unix control sockets on macOS.
    profile = Path(tempfile.mkdtemp(prefix="mw-p0-", dir="/tmp" if platform.system() == "Darwin" else None))
    config = profile / "config.json"
    task_env = {**os.environ, "WARDEN_CONFIG": str(config), "AGENT_VM_GUARDED_WRITES": "deny"}
    if platform.system() == "Darwin":
        task_env["TMPDIR"] = "/tmp"
    for key in ["LIMA_HOME", "WARDEN_LOGICAL_LIMA_HOME", "AGENT_VM_STATE_DIR"]:
        task_env.pop(key, None)
    report = {
        "schema": "warden-real-acceptance/1", "synthetic_evidence": False,
        "scope": "real-vm-workbench-network-check", "mode": args.mode,
        "egress": "direct", "provisioning_mode": "monitor", "profile": str(profile), "evidence": str(evidence),
        "host": {"system": platform.system(), "release": platform.release(),
                 "machine": platform.machine(), "macos_version": platform.mac_ver()[0]},
        "binary_sha256": hashlib.sha256(binary.read_bytes()).hexdigest(),
        "started_at": datetime.datetime.now(datetime.timezone.utc).isoformat(),
        "steps": [], "passed": False,
    }
    try:
        build = subprocess.run(["go", "version", "-m", str(binary)], capture_output=True, text=True, timeout=10)
        report["binary_build_info"] = [line.strip() for line in build.stdout.splitlines()
                                       if any(key in line for key in ["vcs.revision=", "vcs.modified=", "GOOS=", "GOARCH="])]
    except (OSError, subprocess.TimeoutExpired):
        report["binary_build_info"] = []
    controller = None

    def save():
        write_json(evidence / "acceptance.json", report)

    def emit(value):
        print(json.dumps(value, ensure_ascii=False), flush=True)

    def call(arguments, value=None, required=True):
        command = [str(binary), "agent", *arguments, "--config", str(config)]
        result = subprocess.run(command, input=None if value is None else json.dumps(value),
                                env=task_env, cwd=profile, capture_output=True, text=True, timeout=50)
        try:
            reply = json.loads(result.stdout)
        except ValueError:
            reply = {"stdout": result.stdout[-4000:], "stderr": result.stderr[-4000:]}
        if required and result.returncode != 0:
            raise RuntimeError(json.dumps({"command": arguments, "exit_code": result.returncode, "reply": reply}, ensure_ascii=False))
        return reply, result.returncode

    def step(name, arguments, value=None):
        reply, code = call(arguments, value)
        report["steps"].append({"name": name, "exit_code": code, "status": reply.get("status")})
        save()
        emit({"stage": name, "status": reply.get("status")})
        return reply

    def wait_job(job_id, timeout):
        deadline, last = time.monotonic() + timeout, None
        while time.monotonic() < deadline:
            reply, code = call(["job", job_id], required=False)
            data = reply.get("data", {})
            if code != 0:
                raise RuntimeError(json.dumps({"job_id": job_id, "reply": reply}, ensure_ascii=False))
            state = (data.get("running"), data.get("message"), data.get("error"),
                     json.dumps(data.get("setup_progress", {}), sort_keys=True))
            if state != last:
                emit({"stage": "job", "id": job_id, "running": state[0],
                      "message": state[1], "error": state[2], "setup_progress": data.get("setup_progress")})
                last = state
            write_json(evidence / "latest-job.json", reply)
            if not data.get("running", False):
                if data.get("error") or data.get("canceled"):
                    raise RuntimeError(json.dumps({"job_id": job_id, "reply": reply}, ensure_ascii=False))
                return
            time.sleep(4)
        raise RuntimeError("acceptance job exceeded its deadline")

    def wait_reply(reply, timeout):
        job_id = reply.get("data", {}).get("id")
        if job_id:
            wait_job(job_id, timeout)

    def interrupt(signum, frame):
        raise InterruptedError("acceptance interrupted; stopping the disposable environment")

    signal.signal(signal.SIGINT, interrupt)
    signal.signal(signal.SIGTERM, interrupt)
    write_json(evidence / "session.json", {"profile": str(profile), "config": str(config)})
    emit({"stage": "profile_created", "profile": str(profile), "evidence": str(evidence)})
    try:
        step("init", ["init"])
        state = profile / "state"
        state.mkdir(exist_ok=True, mode=0o700)
        policy = state / "network"
        # Install trusted tooling before testing destination restrictions; no
        # user project or Agent sign-in is present in this disposable profile.
        allowed = "".join("domain " + d + "\n" for d in args.allow_domain) if args.live_switch else ""
        policy.write_text("mode monitor\nrecord destinations\n" + allowed)
        policy.chmod(0o600)
        step("service_start", ["service.start"])
        controller = json.loads((profile / "control.json").read_text())["pid"]
        password = secrets.token_urlsafe(32)
        step("account_create", ["call", "account.create", "--input", "-"],
             {"username": "p0_acceptance", "password": password, "confirm_password": password})
        step("resources_set", ["call", "resources.set", "--input", "-"],
             {"allocation": {"automatic": False, "memory_gib": 4, "cpus": 2}})
        settings = step("settings_get", ["call", "settings.get"])
        write_json(evidence / "initial-settings.json", settings)
        wait_reply(step("environment_start", ["call", "environment.start", "--input", "-"],
                        {"guest_system": "debian-13"}), args.install_timeout)
        write_json(evidence / "status-after-provisioning.json", step("status_after_provisioning", ["call", "status"]))
        if args.live_switch:
            previous = step("initial_mode", ["call", "status"])
            if not current_network_passed(previous):
                raise RuntimeError("no initial grant for live switch test")
            report["transitions"] = []
            targets = ["block", "monitor"] + (["block"] if args.mode == "block" else [])
            for index, target in enumerate(targets, 1):
                started = time.monotonic()
                subprocess.run([str(binary), "egress", "mode", target], env=task_env, cwd=profile,
                               capture_output=True, check=True, timeout=300)
                seconds = time.monotonic() - started
                current = step("switch_" + target, ["call", "status"])
                write_json(evidence / f"transition-{index}-{target}.json", current)
                passed = verify_transition(previous, current, target)
                report["transitions"].append({"target": target, "seconds": seconds, "passed": passed})
                if not passed:
                    raise RuntimeError("mode switch did not issue a fresh grant in the same VM run")
                previous = current
        elif args.mode == "block":
            wait_reply(step("stop_before_policy_change", ["call", "environment.stop"]), 180)
            rules = ["mode block", "record destinations"] + ["domain " + d for d in args.allow_domain]
            policy.write_text("\n".join(rules) + "\n")
            policy.chmod(0o600)
            wait_reply(step("start_in_block_mode", ["call", "environment.start"]), 360)
        write_json(evidence / "status-after-start.json", step("status_after_start", ["call", "status"]))
        wait_reply(step("network_check", ["call", "network.check"]), 360)
        status = step("final_status", ["call", "status"])
        write_json(evidence / "status-final.json", status)
        report["authorization_observed_at"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
        report["network_passed"] = current_network_passed(status)
        report["passed"] = report["network_passed"]
        if not report["passed"]:
            raise RuntimeError("all 11 checks and a current matching gate authorization are required")
    except Exception as error:
        report["error"] = str(error)
        emit({"stage": "failed", "error": str(error)})
    finally:
        try:
            source = profile / "last-safety-report.json"
            if source.exists():
                safety = json.loads(source.read_text())
                write_json(evidence / "safety-report.json", safety)
                report["network_checks"] = [{"id": c.get("id"), "state": c.get("state"),
                                              "critical": c.get("critical")} for c in safety.get("checks", [])]
        except Exception as error:
            report["passed"] = False
            report["archive_error"] = str(error)
        try:
            reply, code = call(["call", "environment.stop"], required=False)
            if code == 0:
                wait_reply(reply, 180)
            report["cleanup_environment_stop"] = {"exit_code": code, "status": reply.get("status")}
            status, status_code = call(["call", "status"], required=False)
            report["cleanup_vm_stopped"] = status_code == 0 and status.get("data", {}).get("vm_running") is False
        except Exception as error:
            report["cleanup_error"] = str(error)
        if report.get("cleanup_vm_stopped") is not True:
            report["passed"] = False
            report.setdefault("cleanup_error", "could not confirm the disposable VM stopped")
        if controller:
            record = profile / "control.json"
            try:
                current = json.loads(record.read_text())
                if current.get("pid") == controller:
                    os.kill(controller, signal.SIGTERM)
            except (FileNotFoundError, ProcessLookupError):
                pass
        report["completed_at"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
        save()
        emit({"stage": "completed", "passed": report["passed"], "evidence": str(evidence)})
    return 0 if report["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
