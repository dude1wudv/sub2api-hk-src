#!/usr/bin/env python3
"""Preflight one explicitly mapped account. Only an approved apply writes history."""

import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
from datetime import datetime
from decimal import Decimal, localcontext

SOURCE = "sub2api-postgres"
TARGET = "sub2api-branch-postgres"
KINDS = ("billing", "usage", "redemption", "order")
ORDER_FINAL = ("COMPLETED", "CANCELLED", "EXPIRED", "REFUNDED", "PARTIALLY_REFUNDED")
COLUMNS = "kind, source_id, occurred_at, amount, label, status, tokens, currency"
READ = """BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL search_path = pg_catalog, public;
SET LOCAL TIME ZONE 'UTC';
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '120s';
"""


class Blocked(Exception):
    """Only fixed diagnostics and known counter names may reach the operator."""


def psql(container, sql):
    command = ["docker", "exec", "-i", container, "psql", "-X", "-qAt", "-v",
               "ON_ERROR_STOP=1", "-U", "sub2api", "-d", "sub2api"]
    try:
        result = subprocess.run(command, input=sql.encode(), stdout=subprocess.PIPE,
                                stderr=subprocess.DEVNULL, check=True, timeout=360)
        return result.stdout.decode("utf-8")
    except (OSError, subprocess.SubprocessError, UnicodeError):
        raise Blocked(f"{container} 执行异常，核查连接、结构和事务结果后重新预检") from None


# These checks apply to BOTH sides. Unknown states need manual review.
CHECKS = {
    "frozen_balance": "u.frozen_balance <> 0",
    "negative_balance": "u.balance < 0 OR u.balance = 'NaN'::numeric",
    "affiliate_hold": "EXISTS (SELECT 1 FROM user_affiliates WHERE user_id=u.id AND aff_frozen_quota <> 0)",
    "settlement": "EXISTS (SELECT 1 FROM billing_balance_settlements WHERE user_id=u.id AND status NOT IN (4,5))",
    "wallet_delivery": "EXISTS (SELECT 1 FROM live_balance_adjustment_outbox WHERE user_id=u.id AND delivered_at IS NULL)",
    "order_or_refund": f"""EXISTS (SELECT 1 FROM payment_orders WHERE user_id=u.id
        AND (status NOT IN {ORDER_FINAL} OR (paid_at IS NOT NULL AND status IN ('CANCELLED','EXPIRED'))))""",
    "purchase_claim": "EXISTS (SELECT 1 FROM subscription_purchase_claims WHERE user_id=u.id AND status <> 'SUCCEEDED')",
    "batch_image": """EXISTS (SELECT 1 FROM batch_image_jobs WHERE user_id=u.id
        AND (status NOT IN ('completed','cancelled','failed','output_deleted')
             OR (status='completed' AND settled_at IS NULL)))""",
    "deepseek": """EXISTS (SELECT 1 FROM deepseek_suite_operations WHERE user_id=u.id
        AND status NOT IN ('settled','failed','deleted'))""",
    "chat": "EXISTS (SELECT 1 FROM chat_generation_runs WHERE user_id=u.id AND status NOT IN ('done','stopped','error'))",
    "attachment": """EXISTS (SELECT 1 FROM chat_attachment_parses WHERE user_id=u.id
        AND (status NOT IN ('ready','failed') OR (billing_receipt IS NOT NULL AND NOT billing_applied)))""",
    "usage_type": "EXISTS (SELECT 1 FROM usage_logs WHERE user_id=u.id AND team_id IS NULL AND billing_type NOT IN (0,1))",
    "redemption": "EXISTS (SELECT 1 FROM redeem_codes WHERE used_by=u.id AND (status <> 'used' OR used_at IS NULL))",
    "ledger": """EXISTS (SELECT 1 FROM billing_usage_entries b
        LEFT JOIN usage_logs l ON l.id=b.usage_log_id
        WHERE b.user_id=u.id
          AND (NOT b.applied OR b.user_id IS DISTINCT FROM l.user_id
               OR b.billing_type <> l.billing_type OR abs(b.delta_usd) <> abs(l.actual_cost)))
        OR EXISTS (SELECT 1 FROM usage_logs l JOIN billing_usage_entries b ON b.usage_log_id=l.id
                   WHERE l.user_id=u.id AND b.user_id<>u.id)""",
}


REVIEW = {
    "balance": "u.balance > 0",
    "subscription": """EXISTS (SELECT 1 FROM user_subscriptions WHERE user_id=u.id
        AND deleted_at IS NULL AND status<>'expired' AND expires_at>now())""",
    "team": """EXISTS (SELECT 1 FROM teams WHERE owner_user_id=u.id AND deleted_at IS NULL)
        OR EXISTS (SELECT 1 FROM team_members WHERE user_id=u.id AND deleted_at IS NULL AND status<>'removed')""",
    "affiliate": "EXISTS (SELECT 1 FROM user_affiliates WHERE user_id=u.id AND aff_quota<>0)",
}


def profile_sql(uid):
    flags = ",\n".join(f"'{name}', ({condition})" for name, condition in CHECKS.items())
    review = ",\n".join(f"'{name}', ({condition})" for name, condition in REVIEW.items())
    return f"""SELECT jsonb_build_object(
        'cluster', (SELECT system_identifier::text FROM pg_control_system()),
        'branch', to_regclass('public.branch_supply') IS NOT NULL,
        'identity', encode(sha256(convert_to(lower(btrim(u.email)), 'UTF8')), 'hex'),
        'review', jsonb_build_object({review}),
        'checks', jsonb_build_object({flags}))
    FROM users u
    WHERE u.id={uid} AND u.deleted_at IS NULL AND u.status='active' AND u.role='user'
      AND lower(btrim(u.email)) LIKE '_%@_%' AND lower(btrim(u.email)) NOT LIKE '%.invalid'
      AND NOT EXISTS (SELECT 1 FROM users other WHERE other.id<>u.id AND other.deleted_at IS NULL
                      AND lower(btrim(other.email))=lower(btrim(u.email)))
      AND EXISTS (SELECT 1 FROM auth_identities a WHERE a.user_id=u.id
                  AND a.provider_type='email' AND a.provider_key='email'
                  AND a.provider_subject=lower(btrim(u.email)) AND a.verified_at IS NOT NULL)"""


def profile(container, uid):
    raw = psql(container, READ + profile_sql(uid) + ";\nCOMMIT;\n")
    if not raw.strip():
        raise Blocked(f"{container} 用户缺失、不可用或缺少唯一已验证邮箱")
    data = json.loads(raw)
    if (data.keys() != {"cluster", "identity", "checks", "branch", "review"}
            or not re.fullmatch(r"[0-9]+", data["cluster"])
            or not re.fullmatch(r"[a-f0-9]{64}", data["identity"])
            or data["review"].keys() != REVIEW.keys()
            or not all(type(value) is bool for value in data["review"].values())
            or data["checks"].keys() != CHECKS.keys()):
        raise Blocked("身份预检响应异常")
    if data["branch"] is not (container == TARGET):
        raise Blocked("主分站标识异常，请核对容器、数据卷及分站供货初始化状态")
    pending = [key for key in CHECKS if data["checks"][key] is not False]
    if pending:
        raise Blocked(f"{container} 需先处理 " + ", ".join(pending))
    return data


def guard(uid, expected):
    # Recheck in the very snapshot used to read or write. No raw email in SQL.
    return f"""DO $guard$
    BEGIN
      IF ({profile_sql(uid)}) IS DISTINCT FROM '{json.dumps(expected)}'::jsonb THEN
        RAISE EXCEPTION 'identity or pending state changed';
      END IF;
    END; $guard$;
"""


def projection(uid):
    # Only typed scalar values and fixed labels leave the source. Team charges
    # belong to a separate wallet. An old ledger entry replaces its fallback.
    return f"""SELECT 'billing' AS kind, CAST(l.id AS text) AS source_id,
        coalesce(b.created_at,l.created_at) AS occurred_at,
        coalesce(b.delta_usd,l.actual_cost) AS amount,
        CASE WHEN l.billing_type=1 THEN '订阅计费' ELSE '余额计费' END AS label,
        CASE WHEN b.id IS NULL THEN 'recorded' ELSE 'applied' END AS status,
        CAST(NULL AS bigint) AS tokens, 'USD' AS currency
      FROM usage_logs l LEFT JOIN billing_usage_entries b
        ON b.usage_log_id=l.id AND b.user_id=l.user_id
      WHERE l.user_id={uid} AND l.team_id IS NULL
    UNION ALL
    SELECT 'usage', CAST(id AS text), created_at, actual_cost,
        (CASE WHEN billing_type=1 THEN '订阅用量' ELSE '余额用量' END) ||
        CASE WHEN coalesce(nullif(requested_model,''),model) ~ '^[a-zA-Z0-9._:/+-]{{1,128}}$'
                  AND lower(coalesce(nullif(requested_model,''),model)) NOT LIKE 'sk-%'
             THEN ' · ' || coalesce(nullif(requested_model,''),model) ELSE '' END, 'recorded',
        CAST(input_tokens AS bigint)+output_tokens+cache_creation_tokens+cache_read_tokens, 'USD'
      FROM usage_logs WHERE user_id={uid} AND team_id IS NULL
    UNION ALL
    SELECT 'redemption', CAST(id AS text), used_at, value,
        CASE type WHEN 'balance' THEN '余额兑换' WHEN 'admin_balance' THEN '余额调整'
          WHEN 'concurrency' THEN '并发兑换' WHEN 'admin_concurrency' THEN '并发调整'
          WHEN 'subscription' THEN '订阅兑换' WHEN 'invitation' THEN '邀请兑换'
          ELSE '其他兑换' END, 'used', NULL,
        CASE WHEN type IN ('balance','admin_balance') THEN 'USD' END
      FROM redeem_codes WHERE used_by={uid} AND status='used'
    UNION ALL
    SELECT 'order', CAST(id AS text), created_at, pay_amount,
        CASE WHEN order_type='subscription' THEN '订阅订单' ELSE '充值订单' END,
        CASE WHEN status IN {ORDER_FINAL} THEN status END, NULL,
        CASE WHEN payment_type='balance' THEN 'USD'
             ELSE coalesce(nullif(upper(trim(provider_snapshot->>'currency')),''),'CNY') END
      FROM payment_orders WHERE user_id={uid}"""


def audit_sql(uid):
    # Independent totals over base tables, never over the projected UNION.
    return f"""SELECT json_build_array(
        count(*), coalesce(sum(actual_cost),0)::text,
        coalesce(sum(input_tokens::bigint+output_tokens+cache_creation_tokens+cache_read_tokens),0),
        (SELECT count(*) FROM redeem_codes WHERE used_by={uid}),
        (SELECT count(*) FROM payment_orders WHERE user_id={uid}))
        FROM usage_logs WHERE user_id={uid} AND team_id IS NULL;
"""


def snapshot_sql(uid, expected, source, keys=()):
    query = projection(uid) if source else f"SELECT {COLUMNS} FROM public.branch_history WHERE user_id={uid}"
    copy = f"""COPY (
      SELECT kind, source_id, to_char(occurred_at,'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
             trim_scale(amount), label, status, tokens,
             CASE WHEN currency ~ '^[A-Z]{{3}}$' THEN currency
                  WHEN currency IS NOT NULL THEN 'invalid' END
      FROM ({query}) h
    ) TO STDOUT;
"""
    if source:
        copy += audit_sql(uid)
    else:
        if keys:
            # Check only matching source IDs. Don't fetch other users' records.
            pairs = json.dumps(list(keys), separators=(",", ":"))
            copy = f"""SELECT 'owner_conflict' WHERE EXISTS (
                SELECT 1 FROM public.branch_history h
                JOIN jsonb_array_elements('{pairs}'::jsonb) AS k(pair)
                  ON h.kind=(pair->>0) AND h.source_id=(pair->>1)
                WHERE h.user_id<>{uid});
""" + copy
        copy = r"""SELECT to_regclass('public.branch_history') IS NOT NULL AS present \gset
\if :present
""" + copy + "\\endif\n"
    return READ + guard(uid, expected) + copy + "COMMIT;\n"


LABELS = {
    "billing": ("余额计费", "订阅计费"),
    "usage": ("余额用量", "订阅用量"),
    "redemption": ("余额兑换", "余额调整", "并发兑换", "并发调整", "订阅兑换", "邀请兑换", "其他兑换"),
    "order": ("订阅订单", "充值订单"),
}
STATUSES = {"billing": ("recorded", "applied"), "usage": ("recorded",),
            "redemption": ("used",), "order": ORDER_FINAL}


def parse_rows(raw):
    """Validate the entire COPY text alphabet before reuse on psql stdin."""
    rows = {}
    for line in raw.splitlines():
        if line == "owner_conflict":
            raise Blocked("原站历史键已归属其他分站用户")
        kind, key, stamp, amount, label, status, tokens, currency = line.split("\t")
        noncash = kind == "redemption" and label not in ("余额兑换", "余额调整")
        valid_currency = (bool(re.fullmatch("[A-Z]{3}", currency)) if kind == "order"
                          else currency == (r"\N" if noncash else "USD"))
        if (kind not in KINDS or not re.fullmatch("[1-9][0-9]{0,18}", key)
                or not re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]{6}Z", stamp)
                or not re.fullmatch(r"-?[0-9]+(?:\.[0-9]+)?", amount)
                or not (label in LABELS[kind] or (kind == 'usage' and re.fullmatch(
                    r"(?:余额|订阅)用量 · (?![sS][kK]-)[a-zA-Z0-9._:/+-]{1,128}", label)))
                or status not in STATUSES[kind]
                or not (re.fullmatch("[0-9]+", tokens) if kind == "usage" else tokens == r"\N")
                or not valid_currency):
            raise Blocked("历史字段不符合合同")
        datetime.strptime(stamp, "%Y-%m-%dT%H:%M:%S.%fZ")
        if (kind, key) in rows:
            raise Blocked("历史来源键重复")
        rows[kind, key] = line
    return rows


def summarize(rows):
    counts = dict.fromkeys(KINDS, 0)
    amounts = {}
    total_tokens = 0
    with localcontext() as ctx:
        ctx.prec = 50
        for line in rows.values():
            kind, _, _, value, label, status, tokens, currency = line.split("\t")
            counts[kind] += 1
            if kind == "usage":
                total_tokens += int(tokens)
            unit = label if currency == r"\N" else currency
            group = f"{kind}/{status}/{unit}"
            amounts[group] = amounts.get(group, Decimal(0)) + Decimal(value)
    return {"counts": counts, "tokens": total_tokens,
            "amounts": {key: format(value, "f") for key, value in amounts.items()}}


def read_source(uid, expected):
    data = psql(SOURCE, snapshot_sql(uid, expected, True))
    payload, _, audit = data.rstrip("\n").rpartition("\n")
    usage, cost, tokens, redeemed, orders = json.loads(audit)
    rows = parse_rows(payload)
    totals = summarize(rows)
    if (totals["counts"] != dict(billing=usage, usage=usage, redemption=redeemed, order=orders)
            or totals["tokens"] != tokens
            or Decimal(totals["amounts"].get("usage/recorded/USD", "0")) != Decimal(cost)):
        raise Blocked("来源行数、用量费用或 token 对账不一致")
    return rows, totals


def write_sql(uid, expected, rows):
    # No overwrite. Compare every field in both directions before COMMIT,
    # including NULLs, existing keys and any concurrent extra rows.
    payload = "".join(line + "\n" for line in rows.values())
    return f"""BEGIN;
SET LOCAL search_path = pg_catalog, public;
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '120s';
{guard(uid, expected)}
CREATE TABLE IF NOT EXISTS public.branch_history (
    user_id bigint NOT NULL, kind text NOT NULL, source_id text NOT NULL,
    occurred_at timestamptz NOT NULL, amount numeric NOT NULL,
    label text NOT NULL, status text NOT NULL, tokens bigint, currency text,
    PRIMARY KEY (user_id, kind, source_id)
);
LOCK TABLE public.branch_history IN SHARE ROW EXCLUSIVE MODE;
CREATE INDEX IF NOT EXISTS branch_history_timeline ON public.branch_history
    (user_id, kind, occurred_at DESC, source_id DESC);
DO $lock$ BEGIN
    PERFORM id FROM users WHERE id={uid} FOR UPDATE;
    PERFORM id FROM auth_identities WHERE user_id={uid} FOR UPDATE;
END; $lock$;
{guard(uid, expected)}
CREATE TEMP TABLE incoming ON COMMIT DROP AS
    SELECT {COLUMNS} FROM public.branch_history WITH NO DATA;
COPY incoming ({COLUMNS}) FROM STDIN;
{payload}\\.
ALTER TABLE incoming ADD PRIMARY KEY (kind, source_id);
INSERT INTO public.branch_history (user_id, {COLUMNS})
    SELECT {uid}, {COLUMNS} FROM incoming
    ON CONFLICT (user_id, kind, source_id) DO NOTHING;
DO $verify$ BEGIN
    IF (SELECT count(*) FROM incoming) <> {len(rows)}
       OR (SELECT count(*) FROM public.branch_history WHERE user_id={uid}) <> {len(rows)}
       OR EXISTS (SELECT {COLUMNS} FROM incoming EXCEPT
                  SELECT {COLUMNS} FROM public.branch_history WHERE user_id={uid})
       OR EXISTS (SELECT 1 FROM public.branch_history h JOIN incoming i USING (kind, source_id)
                  WHERE h.user_id<>{uid})
    THEN RAISE EXCEPTION 'history reconciliation failed';
    END IF;
END; $verify$;
{guard(uid, expected)}
COMMIT;
"""


def run(source_id, target_id, *, apply=False, frozen=False, confirm=None):
    if os.environ.get("BRANCH_SITE") != "true":
        raise Blocked("仅允许 BRANCH_SITE=true")
    if any(type(uid) is not int or not 0 < uid < 2**63 for uid in (source_id, target_id)):
        raise Blocked("必须明确指定两端有效用户 ID")
    if apply and not (frozen and confirm and re.fullmatch("[0-9a-f]{64}", confirm)):
        raise Blocked("导入需要 --confirm-frozen 和 --confirm-plan")
    if not apply and (frozen or confirm is not None):
        raise Blocked("预检无需导入确认参数")

    src = profile(SOURCE, source_id)
    dst = profile(TARGET, target_id)
    if src["cluster"] == dst["cluster"]:
        raise Blocked("两端数据库集群相同")
    if src["identity"] != dst["identity"]:
        raise Blocked("两端已验证邮箱不一致")

    rows, totals = read_source(source_id, src)
    existing = parse_rows(psql(TARGET, snapshot_sql(target_id, dst, False, rows)))
    if any(rows.get(key) != line for key, line in existing.items()):
        raise Blocked("目标多出历史或同键内容冲突")
    plan = hashlib.sha256(json.dumps([source_id, target_id, src, dst], sort_keys=True).encode())
    for key in sorted(rows):
        plan.update(b"=" if key in existing else b"+")
        plan.update(rows[key].encode())
        plan.update(b"\n")
    result = {"mode": "apply" if apply else "preflight", "plan": plan.hexdigest(),
              "review": {"source": src["review"], "target": dst["review"]},
              "source": totals, "existing": summarize(existing),
              "missing": len(rows) - len(existing)}
    if apply:
        if confirm != result["plan"]:
            raise Blocked("预检摘要不匹配，请重新核对身份和两端历史")
        if result["missing"]:
            psql(TARGET, write_sql(target_id, dst, rows))
        after = parse_rows(psql(TARGET, snapshot_sql(target_id, dst, False, rows)))
        if after != rows:
            raise Blocked("导入后复核不一致，请保留现场并核查提交结果")
        if read_source(source_id, src)[0] != rows:
            raise Blocked("导入后来源发生变化，请保持停写并重新对账")
        result["verified"] = summarize(after)
    return result


class Parser(argparse.ArgumentParser):
    def error(self, message):
        self.exit(2, "参数错误，请查看 --help\n")


def main(argv=None):
    parser = Parser(description="分站单用户历史预检，默认只读", allow_abbrev=False)
    parser.add_argument("--source-user-id", type=int, required=True)
    parser.add_argument("--target-user-id", type=int, required=True)
    parser.add_argument("--apply", action="store_true", help="仅限另行授权的历史导入")
    parser.add_argument("--confirm-frozen", action="store_true", help="确认两端已停写并排空")
    parser.add_argument("--confirm-plan", help="已核准的预检摘要")
    args = parser.parse_args(argv)
    try:
        result = run(args.source_user_id, args.target_user_id, apply=args.apply,
                     frozen=args.confirm_frozen, confirm=args.confirm_plan)
    except Blocked as exc:
        print(str(exc), file=sys.stderr)
        return 1
    except (KeyError, TypeError, ValueError, AttributeError, ArithmeticError):
        print("历史数据或预检响应异常，需人工复核", file=sys.stderr)
        return 1
    print(json.dumps(result, ensure_ascii=False, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
