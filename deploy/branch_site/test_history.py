"""Offline tests. Never invoke Docker or open a database outside memory."""

import contextlib
import io
import json
import os
import re
import sqlite3
import subprocess
import unittest
from unittest.mock import patch

if __package__:
    from . import history as h
else:
    import history as h


STAMP = "2026-01-01T00:00:00.123456Z"
BILL = f"billing\t1\t{STAMP}\t-0.0000000001\t余额计费\tapplied\t\\N\tUSD\n"
USAGE = f"usage\t1\t{STAMP}\t0.0000000001\t余额用量\trecorded\t4294967302\tUSD\n"
REDEEM = f"redemption\t2\t{STAMP}\t-123.04\t余额调整\tused\t\\N\tUSD\n"
ORDER = f"order\t3\t{STAMP}\t100.5\t订阅订单\tCOMPLETED\t\\N\tCNY\n"
DATA = BILL + USAGE + REDEEM + ORDER
AUDIT = '[1,"0.0000000001",4294967302,1,1]' + "\n"


def identity(cluster="101", email="a", branch=None, **checks):
    return json.dumps({"cluster": cluster, "identity": email * 64,
                       "branch": cluster == "202" if branch is None else branch,
                       "review": dict.fromkeys(h.REVIEW, False),
                       "checks": {**dict.fromkeys(h.CHECKS, False), **checks}})


class ProjectionTests(unittest.TestCase):
    def test_postgres_copy_patterns(self):
        self.assertIn("^[A-Z]{3}$", h.snapshot_sql(11, {}, True))
        self.assertIn("{1,128}$", h.projection(11))

    def setUp(self):
        self.db = sqlite3.connect(":memory:")
        self.db.create_function("regexp", 2, lambda pattern, value: int(bool(re.fullmatch(pattern, value or ""))))
        self.addCleanup(self.db.close)
        # Only the columns needed by the production projection and guards.
        self.db.executescript("""
            CREATE TABLE users(id, frozen_balance, balance);
            INSERT INTO users VALUES(11,0,5);
            CREATE TABLE user_affiliates(user_id,aff_frozen_quota,aff_quota);
            CREATE TABLE user_subscriptions(user_id,deleted_at,status,expires_at);
            CREATE TABLE teams(owner_user_id,deleted_at);
            CREATE TABLE team_members(user_id,deleted_at,status);
            CREATE TABLE billing_balance_settlements(user_id,status);
            CREATE TABLE live_balance_adjustment_outbox(user_id,delivered_at);
            CREATE TABLE subscription_purchase_claims(user_id,status);
            CREATE TABLE batch_image_jobs(user_id,status,settled_at);
            CREATE TABLE deepseek_suite_operations(user_id,status);
            CREATE TABLE chat_generation_runs(user_id,status);
            CREATE TABLE chat_attachment_parses(user_id,status,billing_receipt,billing_applied);
            CREATE TABLE usage_logs(id,user_id,team_id,created_at,billing_type,actual_cost,
                input_tokens,output_tokens,cache_creation_tokens,cache_read_tokens);
            CREATE TABLE billing_usage_entries(id,usage_log_id,user_id,created_at,billing_type,applied,delta_usd);
            CREATE TABLE redeem_codes(id,used_by,used_at,type,value,status,code,notes);
            CREATE TABLE payment_orders(id,user_id,created_at,pay_amount,order_type,status,
                payment_type,provider_snapshot,paid_at);
            INSERT INTO usage_logs VALUES (1,11,NULL,'t1',0,3,2147483647,2,5,6),
                (2,11,NULL,'t2',1,0,0,0,0,0),(3,11,99,'team',0,500,0,0,0,0),
                (4,12,NULL,'other',1,20,0,0,0,0);
            INSERT INTO billing_usage_entries VALUES (7,1,11,'t3',0,1,-3);
            INSERT INTO redeem_codes VALUES (1,11,'t4','admin_balance',-10,'used','PRIVATE','PRIVATE'),
                (2,11,'t5','concurrency',4,'used','PRIVATE','PRIVATE'),
                (3,12,'other','balance',10,'used','PRIVATE','PRIVATE');
            INSERT INTO payment_orders VALUES (1,11,'t6',10,'subscription','COMPLETED','balance',NULL,'t7'),
                (2,11,'t8',9,'balance','REFUNDED','external','{"currency":" eur ","other":"PRIVATE"}','t9'),
                (3,11,'t10',5,'balance','EXPIRED','external',NULL,NULL),
                (4,12,'other',25,'balance','PENDING','external',NULL,NULL);
        """)

        self.db.executescript("""
            ALTER TABLE usage_logs ADD COLUMN model;
            ALTER TABLE usage_logs ADD COLUMN requested_model;
            UPDATE usage_logs SET model='example-model', requested_model='public-model' WHERE id=1;
        """)

    def check_flags(self):
        # SQLite uses CAST in place of PostgreSQL's numeric suffix.
        flags = [f"({sql.replace('::numeric', '')})" for sql in h.CHECKS.values()]
        result = self.db.execute("SELECT " + ",".join(flags) + " FROM users u").fetchone()
        return [key for key, value in zip(h.CHECKS, result) if value]

    def test_scoped_projection_and_ledger_fallback(self):
        rows = self.db.execute(h.projection(11).replace(" ~ ", " REGEXP ")).fetchall()
        self.assertEqual(len(rows), 9)
        self.assertNotIn("PRIVATE", repr(rows))
        index = {row[:2]: row[2:] for row in rows}
        self.assertEqual(index["billing", "1"], ("t3", -3, "余额计费", "applied", None, "USD"))
        self.assertEqual(index["billing", "2"], ("t2", 0, "订阅计费", "recorded", None, "USD"))
        self.assertEqual(index["usage", "1"], ("t1", 3, "余额用量 · public-model", "recorded", 2147483660, "USD"))
        self.assertEqual(index["redemption", "1"], ("t4", -10, "余额调整", "used", None, "USD"))
        self.assertEqual(index["redemption", "2"][-1], None)
        self.assertEqual([index["order", str(i)][-1] for i in (1, 2, 3)], ["USD", "EUR", "CNY"])
        self.assertEqual(self.check_flags(), [])

    def test_every_inflight_condition(self):
        mutations = {
            "frozen_balance": "UPDATE users SET frozen_balance=1",
            "negative_balance": "UPDATE users SET balance=-1",
            "affiliate_hold": "INSERT INTO user_affiliates VALUES (11,1,0)",
            "settlement": "INSERT INTO billing_balance_settlements VALUES (11,6)",
            "wallet_delivery": "INSERT INTO live_balance_adjustment_outbox VALUES (11,NULL)",
            "order_or_refund": "UPDATE payment_orders SET status='REFUND_PENDING' WHERE id=1",
            "purchase_claim": "INSERT INTO subscription_purchase_claims VALUES (11,'PENDING')",
            "batch_image": "INSERT INTO batch_image_jobs VALUES (11,'settling',NULL)",
            "deepseek": "INSERT INTO deepseek_suite_operations VALUES (11,'awaiting_meter')",
            "chat": "INSERT INTO chat_generation_runs VALUES (11,'running')",
            "attachment": "INSERT INTO chat_attachment_parses VALUES (11,'ready','receipt',0)",
            "redemption": "UPDATE redeem_codes SET used_at=NULL WHERE id=1",
            "usage_type": "UPDATE usage_logs SET billing_type=7 WHERE id=2",
            "ledger": "UPDATE billing_usage_entries SET delta_usd=-4",
        }
        self.assertEqual(mutations.keys(), h.CHECKS.keys())
        for name, sql in mutations.items():
            with self.subTest(name=name):
                self.db.execute(sql)
                self.assertEqual(self.check_flags(), [name])
                self.db.rollback()

    def test_rights_requiring_manual_review(self):
        self.db.create_function("now", 0, lambda: 100)
        self.db.execute("INSERT INTO user_subscriptions VALUES(11,NULL,'active',101)")
        self.db.execute("INSERT INTO teams VALUES(11,NULL)")
        self.db.execute("INSERT INTO user_affiliates VALUES(11,0,4)")
        for name, sql in h.REVIEW.items():
            self.assertEqual(self.db.execute(f"SELECT ({sql}) FROM users u").fetchone(), (1,), name)
        self.assertEqual(self.check_flags(), [])

    def test_settlement_and_payment_states(self):
        for state in range(7):
            self.db.execute("INSERT INTO billing_balance_settlements VALUES(11,?)", (state,))
            self.assertEqual(self.check_flags(), [] if state in (4, 5) else ["settlement"])
            self.db.rollback()
        for state in ("PENDING", "PAID", "RECHARGING", "FAILED", "REFUND_REQUESTED",
                      "REFUNDING", "REFUND_FAILED", "UNKNOWN", "CANCELLED"):
            self.db.execute("UPDATE payment_orders SET status=? WHERE id=1", (state,))
            self.assertEqual(self.check_flags(), ["order_or_refund"])
            self.db.rollback()


class WorkflowTests(unittest.TestCase):
    def setUp(self):
        env = patch.dict(os.environ, {"BRANCH_SITE": "true"})
        env.start()
        self.addCleanup(env.stop)
        mock = patch.object(h.subprocess, "run", side_effect=self.fake)
        self.process = mock.start()
        self.addCleanup(mock.stop)
        self.source = DATA + AUDIT
        self.target = ""
        self.users = {h.SOURCE: identity(), h.TARGET: identity("202")}
        self.calls = []
        self.writes = []
        self.ignore_write = False
        self.source_drift = False

    def fake(self, command, *, input, stdout, stderr, check, timeout):
        container = command[3]
        self.assertEqual(command, ["docker", "exec", "-i", container, "psql", "-X", "-qAt",
                                   "-v", "ON_ERROR_STOP=1", "-U", "sub2api", "-d", "sub2api"])
        self.assertEqual(stderr, subprocess.DEVNULL)
        self.assertTrue(check)
        sql = input.decode()
        self.calls.append((container, sql))
        if sql.startswith(h.READ):
            self.assertNotRegex(sql, r"(?i)\b(UPDATE|DELETE|DROP|INSERT|CREATE|ALTER|TRUNCATE)\b")
            self.assertIn("a.verified_at IS NOT NULL", sql)
            self.assertIn("u.deleted_at IS NULL", sql)
            self.assertIn("u.id=11" if container == h.SOURCE else "u.id=23", sql)
            if "COPY (" not in sql:
                data = self.users[container]
            elif container == h.SOURCE:
                self.assertIn("json_build_array", sql)
                data = self.source
            else:
                self.assertIn("to_regclass('public.branch_history')", sql)
                self.assertIn(r"\if :present", sql)
                data = self.target
        else:
            self.assertEqual(container, h.TARGET)
            self.writes.append(sql)
            match = re.search(r"FROM STDIN;\n(.*?)\\\.\n", sql, re.S)
            self.assertIsNotNone(match)
            if not self.ignore_write:
                self.target = match.group(1)
            if self.source_drift:
                self.source = self.source.replace("100.5", "100.6")
            data = ""
        return subprocess.CompletedProcess(command, 0, data.encode())

    def test_branch_gate_and_required_confirmation(self):
        for flag in ("", "True", "false"):
            with patch.dict(os.environ, {"BRANCH_SITE": flag}):
                with self.assertRaises(h.Blocked):
                    h.run(11, 23)
        for uid in (0, -1, 2**63, True, "11;DELETE"):
            with self.assertRaises(h.Blocked):
                h.run(uid, 23)
        for opts in ({}, {"confirm": "a"*64}, {"frozen": True}):
            with self.assertRaises(h.Blocked):
                h.run(11, 23, apply=True, **opts)
        self.process.assert_not_called()

    def test_identity_and_pending_fail_before_copy(self):
        for value in ("", identity("101", branch=True), identity("202", branch=False),
                      identity("202", "b"), identity("202", settlement=True),
                      identity("202", chat=None), identity("202", extra=False)):
            self.users[h.TARGET] = value
            with self.assertRaises(h.Blocked):
                h.run(11, 23)
        self.users[h.SOURCE] = identity(attachment=True)
        with self.assertRaises(h.Blocked):
            h.run(11, 23)
        self.assertFalse(any("COPY " in sql for _, sql in self.calls))
        self.assertEqual(self.writes, [])

    def test_preflight_apply_and_replay(self):
        self.target = BILL
        result = h.run(11, 23)
        self.assertEqual(self.writes, [])
        self.assertEqual(result["missing"], 3)
        self.assertEqual(result["source"]["counts"], dict.fromkeys(h.KINDS, 1))
        self.assertEqual(result["source"]["tokens"], 4294967302)
        self.assertEqual(result["source"]["amounts"]["billing/applied/USD"], "-0.0000000001")
        self.assertNotIn("a"*64, json.dumps(result))
        self.assertIn("h.user_id<>23", self.calls[-1][1])
        done = h.run(11, 23, apply=True, frozen=True, confirm=result["plan"])
        self.assertEqual(done["verified"], result["source"])
        self.assertEqual(len(self.writes), 1)
        sql = self.writes[0]
        self.assertIn("PRIMARY KEY (user_id, kind, source_id)", sql)
        self.assertIn("SELECT 23, kind, source_id", sql)
        self.assertIn("ON CONFLICT (user_id, kind, source_id) DO NOTHING", sql)
        self.assertIn("FROM incoming EXCEPT", sql)
        self.assertIn("h.user_id<>23", sql)
        self.assertIn("FOR UPDATE", sql)
        self.assertTrue(sql.rstrip().endswith("COMMIT;"))
        self.assertNotRegex(sql, r"(?i)\b(UPDATE\s+users|DELETE|TRUNCATE|MERGE)\b")
        replay = h.run(11, 23)
        self.assertEqual(replay["missing"], 0)
        h.run(11, 23, apply=True, frozen=True, confirm=replay["plan"])
        self.assertEqual(len(self.writes), 1)

    def test_changed_target_source_and_stale_plan(self):
        plan = h.run(11, 23)["plan"]
        self.target = BILL
        with self.assertRaises(h.Blocked):
            h.run(11, 23, apply=True, frozen=True, confirm=plan)
        self.target = ""
        self.source = self.source.replace("100.5", "100.4")
        with self.assertRaises(h.Blocked):
            h.run(11, 23, apply=True, frozen=True, confirm=plan)
        for invalid in ("owner_conflict\n", BILL + BILL, BILL.replace("applied", "recorded"),
                        ORDER.replace("\t3\t", "\t9\t")):
            self.target = invalid
            with self.assertRaises(h.Blocked):
                h.run(11, 23)
        self.assertEqual(self.writes, [])

    def test_independent_source_audit_and_postcommit_mismatch(self):
        for invalid in (DATA + BILL + AUDIT, DATA + '[1,"0",4294967302,1,1]',
                        DATA + '[1,"0.0000000001",0,1,1]', DATA + '[1,"0.0000000001",4294967302,1,2]'):
            self.source = invalid
            with self.assertRaises(h.Blocked):
                h.run(11, 23)
        self.source = DATA + AUDIT
        self.ignore_write = True
        with self.assertRaisesRegex(h.Blocked, "复核"):
            h.run(11, 23, apply=True, frozen=True, confirm=h.run(11, 23)["plan"])

    def test_empty_history(self):
        self.source = '[0,"0",0,0,0]\n'
        plan = h.run(11, 23)
        self.assertEqual(plan["missing"], 0)
        h.run(11, 23, apply=True, frozen=True, confirm=plan["plan"])
        self.assertEqual(self.writes, [])

    def test_drift_after_commit_stops_without_cleanup(self):
        self.source_drift = True
        plan = h.run(11, 23)["plan"]
        with self.assertRaisesRegex(h.Blocked, "来源发生变化"):
            h.run(11, 23, apply=True, frozen=True, confirm=plan)
        self.assertEqual(len(self.writes), 1)
        self.assertEqual(self.target, DATA)

    def test_no_raw_errors_or_untrusted_copy_fields(self):
        for bad in (BILL.replace("余额计费", r"\."), USAGE.replace("4294967302", "-1"),
                    BILL.replace("applied", "PRIVATE"), ORDER.replace("CNY", "private"),
                    BILL.replace("-0.0000000001", "NaN"), REDEEM.replace("used", "PRIVATE\n")):
            with self.assertRaises((h.Blocked, ValueError)):
                h.parse_rows(bad)
        self.process.side_effect = subprocess.CalledProcessError(1, "PRIVATE", stderr=b"PRIVATE")
        out = io.StringIO()
        with contextlib.redirect_stderr(out), contextlib.redirect_stdout(out):
            self.assertEqual(h.main(["--source-user-id", "11", "--target-user-id", "23"]), 1)
            with self.assertRaises(SystemExit):
                h.main(["--source-user-id", "PRIVATE"])
        self.assertNotIn("PRIVATE", out.getvalue())
        self.assertEqual(self.writes, [])


if __name__ == "__main__":
    unittest.main()
