import copy
import datetime
import importlib.util
from pathlib import Path
import sys
import unittest

sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location("real_network_acceptance", Path(__file__).with_name("real-network-acceptance.py"))
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class RealNetworkVerdictTest(unittest.TestCase):
    def setUp(self):
        self.now = datetime.datetime(2026, 12, 27, tzinfo=datetime.timezone.utc)
        report = {
            "id": "report", "run_id": "current-run", "configuration": "current-config", "policy": "warden-safety/5",
            "checks": [{"id": name, "critical": True, "state": "passed", "evidence": "observed by real check"}
                       for name in module.REQUIRED_CHECKS],
        }
        self.status = {"data": {"ready": True, "vm_running": True, "network_open": True, "network_paused": False,
                       "safety": {"report": report, "gate": {"mode": "open", "run_id": "current-run",
                           "configuration": "current-config", "policy": "warden-safety/5", "report": {"id": "report"},
                           "until": (self.now + datetime.timedelta(seconds=60)).isoformat()}}}}

    def passes(self, status):
        return module.current_network_passed(status, self.now)

    def test_live_switch_requires_same_run_new_grant_and_target_mode(self):
        old = self.status["data"]["safety"]["gate"]
        old.update(epoch=2, security_mode="monitor")
        after = copy.deepcopy(self.status)
        safety = after["data"]["safety"]
        gate = safety["gate"]
        gate.update(epoch=3, security_mode="block")
        gate["report"]["id"] = safety["report"]["id"] = "new"
        self.assertTrue(module.verify_transition(self.status, after, "block", self.now))
        for key, value in [("run_id", "restart"), ("epoch", 2), ("security_mode", "monitor")]:
            changed = copy.deepcopy(after)
            changed["data"]["safety"]["gate"][key] = value
            if key == "run_id":
                changed["data"]["safety"]["report"][key] = value
            self.assertFalse(module.verify_transition(self.status, changed, "block", self.now))
        gate["report"]["id"] = safety["report"]["id"] = "report"
        self.assertFalse(module.verify_transition(self.status, after, "block", self.now))

    def test_current_complete_evidence_passes(self):
        self.assertTrue(self.passes(self.status))

    def test_go_lease_timestamps_with_variable_fractional_precision(self):
        gate = self.status["data"]["safety"]["gate"]
        for stamp in ("08:00:00.04797+08:00", "00:00:00.1Z", "00:00:00.123456789Z"):
            with self.subTest(stamp=stamp):
                gate["until"] = "2026-12-27T" + stamp
                self.assertTrue(self.passes(self.status))
        for stamp in ("2026-12-27T00:00:00.000000999Z", None):
            gate["until"] = stamp
            self.assertFalse(self.passes(self.status))

    def test_unknown_advisory_is_reported_without_overriding_required_checks(self):
        self.status["data"]["safety"]["report"]["checks"].append(
            {"id": "third_party_reputation", "critical": False, "state": "unknown", "evidence": "not automatically queried"})
        self.assertTrue(self.passes(self.status))
        self.status["data"]["safety"]["report"]["checks"][-1]["critical"] = True
        self.assertFalse(self.passes(self.status))

    def test_old_or_other_reports_never_establish_current_authorization(self):
        for field, value in [("run_id", "old-run"), ("configuration", "old-config"), ("id", "old-report"), ("policy", "old-policy")]:
            with self.subTest(field=field):
                status = copy.deepcopy(self.status)
                status["data"]["safety"]["report"][field] = value
                self.assertFalse(self.passes(status))

    def test_partial_duplicate_or_evidenceless_checks_fail(self):
        for mutation in ["missing", "duplicate", "failed", "unknown", "no-evidence"]:
            with self.subTest(mutation=mutation):
                status = copy.deepcopy(self.status)
                checks = status["data"]["safety"]["report"]["checks"]
                if mutation == "missing":
                    checks.pop()
                elif mutation == "duplicate":
                    checks[-1] = copy.deepcopy(checks[0])
                elif mutation == "no-evidence":
                    checks[0]["evidence"] = ""
                else:
                    checks[0]["state"] = mutation
                self.assertFalse(self.passes(status))

    def test_closed_paused_expired_or_stopped_state_cannot_pass(self):
        for mutation in ["closed", "paused", "expired", "stopped", "no-timezone"]:
            with self.subTest(mutation=mutation):
                status = copy.deepcopy(self.status)
                data = status["data"]
                if mutation == "closed":
                    data["safety"]["gate"]["mode"] = "closed"
                elif mutation == "paused":
                    data["network_paused"] = True
                elif mutation == "expired":
                    data["safety"]["gate"]["until"] = self.now.isoformat()
                elif mutation == "no-timezone":
                    data["safety"]["gate"]["until"] = "2026-12-27T00:01:00"
                else:
                    data["vm_running"] = False
                self.assertFalse(self.passes(status))


if __name__ == "__main__":
    unittest.main()
