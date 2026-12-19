import json
import unittest
from decimal import Decimal
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest.mock import patch
import catalog
import inputs
import provision


class TestBranchSite(unittest.TestCase):
    def test_markup(self):
        for base, expected in (("0","0"),("0.01","0.012"),("0.02","0.024"),
                               ("0.37","0.44"),("1.28","1.54"),("0.0125","0.02"),
                               ("0.001","0.0012"),("0.04","0.05")):
            self.assertEqual(catalog.markup(base),Decimal(expected))
        for bad in ("0.0001","-1","999999"):
            with self.assertRaises(ValueError):
                catalog.markup(bad)

    def test_separate_credentials(self):
        values = dict(owner="one@example.invalid",operator="two@example.invalid",
                      reserved="three@example.invalid",password="example-only-123")
        inputs.validate(values)
        for change in ({"operator":values["owner"]},{"reserved":"{{hidden}}"},{"password":"x"}):
            with self.assertRaises(ValueError):
                inputs.validate({**values,**change})

    def test_sales_fields(self):
        for field in ("model_pricing","peak_rate_multiplier","image_rate_multiplier",
                      "video_rate_multiplier","audio_stt_price_per_hour"):
            self.assertIn(field,catalog.GROUP)
        for field in ("id","model_routing","fallback_group_id","spending_used_usd","credentials"):
            self.assertNotIn(field,catalog.GROUP)
        row = dict.fromkeys(catalog.GROUP)
        row.update(name="A'B",rate_multiplier=1.28,model_pricing=[{"price":"0.4001"}])
        statement = catalog.initialize({"groups":[[9,"openai","1.28",json.dumps(row)]],
            "channels":[],"links":[],"tiers":[],"prices":[],"uid":4},"test@example.invalid")
        self.assertIn("1.54",statement)
        self.assertIn("0.4001",statement)
        self.assertIn("A''B",statement)
        self.assertIn("Not a fresh installation",statement)
        self.assertNotIn("INSERT INTO accounts",statement)
        self.assertNotIn("INSERT INTO users",statement)

    def test_no_repricing_on_retry(self):
        with TemporaryDirectory() as tmp, patch.object(provision,"JOURNAL",Path(tmp)/"pending"):
            provision.JOURNAL.write_text('{"snapshot":{},"secrets":{}}')
            with patch.object(provision,"sql",side_effect=["f","1"]) as sql:
                result=provision.prepare({"reserved":"reserved@example.invalid"})
                self.assertEqual(result["secrets"],{})
                self.assertEqual(sql.call_count,2)
                self.assertTrue(all(call.args[0].startswith("SELECT") for call in sql.call_args_list))

    def test_lost_journal_stops(self):
        with TemporaryDirectory() as tmp, patch.object(provision,"JOURNAL",Path(tmp)/"pending"):
            with patch.object(provision,"sql",return_value="f"), self.assertRaises(RuntimeError):
                provision.prepare({})

    def test_read_only_main(self):
        with patch.object(provision,"run") as cmd:
            for query in ("SELECT 1;", "SELECT 1", "SELECT 1;\n"):
                provision.sql(query, provision.MAIN)
                wrapped = cmd.call_args.kwargs["data"]
                self.assertTrue(wrapped.startswith("BEGIN READ ONLY;"))
                self.assertTrue(wrapped.endswith("SELECT 1\n;\nCOMMIT;"))

    def test_main_ledger_queries_are_terminated(self):
        import release
        with patch.object(provision, "run", side_effect=["17", "row"]) as cmd:
            self.assertEqual(release.ledger(provision.MAIN), (17, release.digest(b"row")))
            for call in cmd.call_args_list:
                self.assertIn("BEGIN READ ONLY;", call.kwargs["data"])
                self.assertTrue(call.kwargs["data"].endswith(";\nCOMMIT;"))

    def test_local_auth_does_not_follow_redirects(self):
        with patch.object(provision, "HTTPConnection") as constructor:
            conn = constructor.return_value
            response = conn.getresponse.return_value
            response.status = 302
            with self.assertRaises(RuntimeError):
                provision.check_local_usage("sample")
            constructor.assert_called_once_with("127.0.0.1", 8080, timeout=15)
            conn.request.assert_called_once_with("GET", "/v1/usage?days=1",
                                                 headers={"Authorization": "Bearer sample"})
            conn.close.assert_called_once()

    def test_pause_scoped(self):
        state={"snapshot":{"groups":[[57,"openai","1.25",{}]],"uid":12,"slots":2},
               "secrets":{"57":"synthetic"}}
        with patch.object(provision,"issuer") as issue:
            provision.pause({"operator":"op@example.invalid"},state,"image")
            issue.assert_called_once_with("image","pause","op@example.invalid",12,57,0,"synthetic",2,"1.25")


if __name__=="__main__":
    unittest.main()
