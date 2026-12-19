"""Generate new branch records from public sales settings only."""
import json
from decimal import Decimal, ROUND_HALF_UP

# Explicit columns only. Never carry over account IDs, usage, credentials or fallbacks.
GROUP = """name description i18n platform rate_multiplier sort_order
chat_model_policies peak_rate_enabled peak_start peak_end peak_rate_multiplier
allow_image_generation allow_batch_image_generation image_count_billing
image_rate_independent image_rate_multiplier image_price_1k image_price_2k image_price_4k
batch_image_discount_multiplier batch_image_hold_multiplier video_rate_independent
video_rate_multiplier video_price_480p video_price_720p video_price_1080p video_model_prices
web_search_price_per_call search_price_per_1k audio_realtime_price_per_min
audio_tts_price_per_million_chars audio_stt_price_per_hour long_context_pricing_enabled
model_pricing grok_moderation_refusal_price claude_code_only mcp_xml_inject supported_model_scopes
allow_messages_dispatch default_mapped_model messages_dispatch_model_config rpm_limit model_allowlist
timed_discount_enabled timed_discount_start_minute timed_discount_end_minute daily_fallback_multiplier
max_reasoning_effort reasoning_effort_mappings allow_live force_openai_fast free_openai_fast
force_openai_ultrafast free_openai_ultrafast max_reasoning_effort_over_limit""".split()
CHANNEL = """name status model_mapping billing_model_source restrict_models features features_config""".split()
PRICE = """billing_mode per_request_price platform image_input_price time_pricing fast_multiplier
flex_multiplier cache_write_1h_price max_reasoning_effort_multiplier reasoning_effort_multipliers
ultrafast_multiplier cache_write_12h_price models input_price cache_write_price output_price
cache_read_price image_output_price""".split()
TIER = """input_multiplier min_tokens max_tokens tier_label input_price output_price cache_write_price
cache_read_price per_request_price sort_order output_multiplier cache_write_multiplier
cache_read_multiplier cache_write_1h_price cache_write_12h_price""".split()
PROVIDERS = {"openai", "anthropic", "deepseek", "grok", "typesafe", "gemini"}


def markup(value):
    value = Decimal(str(value))
    if value == 0:
        return Decimal("0")
    if value > 0:
        for precision in ("0.01", "0.001", "0.0001"):
            result = (value * Decimal("1.20")).quantize(Decimal(precision), rounding=ROUND_HALF_UP)
            if value < result < 1000000:
                return result
    raise ValueError("Unrepresentable group rate")


def literal(value):
    return "'" + value.replace("'", "''") + "'"


def record(table, columns, link=None):
    fields = ",".join(columns)
    return f"SELECT {fields} FROM {table}" + (" WHERE " + link if link else "")


def source_query(operator):
    # Keep the price JSON in PostgreSQL's numeric representation throughout.
    def payload(tab, fields):
        return f"(SELECT row_to_json(x)::text FROM ({record(tab, fields, 'id=t.id')}) x)"
    return f"""
    WITH principal AS (SELECT * FROM users WHERE lower(email)={literal(operator)}
        AND status='active' AND deleted_at IS NULL),
    public AS (SELECT g.*,u.id uid,u.concurrency slots,
        (NOT u.restrict_public_groups OR EXISTS(SELECT FROM user_allowed_groups a
          WHERE a.user_id=u.id AND a.group_id=g.id)) allowed
        FROM groups g CROSS JOIN principal u
        WHERE NOT g.is_exclusive AND g.status='active' AND g.deleted_at IS NULL),
    eligible AS (SELECT * FROM public WHERE allowed AND subscription_type='standard'
        AND NOT require_oauth_only AND NOT require_privacy_set AND NOT daily_balance_enabled
        AND platform IN ({','.join(map(literal, sorted(PROVIDERS)))})
        AND EXISTS (SELECT FROM account_groups ag JOIN accounts a ON a.id=ag.account_id
          WHERE ag.group_id=public.id AND a.deleted_at IS NULL AND a.status='active' AND a.schedulable)),
    links AS (SELECT cg.* FROM channel_groups cg JOIN eligible g ON g.id=cg.group_id),
    prices AS (SELECT * FROM channel_model_pricing WHERE channel_id IN (SELECT channel_id FROM links))
    SELECT json_build_object(
        'uid',(SELECT id FROM principal),'slots',(SELECT concurrency FROM principal),
        'excluded',ARRAY(SELECT id FROM public EXCEPT SELECT id FROM eligible),
        'groups',ARRAY(SELECT json_build_array(t.id,t.platform,t.rate_multiplier::text,{payload('groups',GROUP)}) FROM eligible t ORDER BY t.id),
        'channels',ARRAY(SELECT json_build_array(t.id,{payload('channels',CHANNEL)}) FROM channels t WHERE id IN (SELECT channel_id FROM links) ORDER BY id),
        'links',ARRAY(SELECT json_build_array(channel_id,group_id) FROM links ORDER BY group_id),
        'prices',ARRAY(SELECT json_build_array(t.id,t.channel_id,{payload('channel_model_pricing',PRICE)}) FROM prices t ORDER BY t.id),
        'tiers',ARRAY(SELECT json_build_array(t.pricing_id,{payload('channel_pricing_intervals',TIER)}) FROM channel_pricing_intervals t WHERE pricing_id IN (SELECT id FROM prices) ORDER BY t.id));
    """


def insert(table, columns, payload, extra, returning=""):
    if set(json.loads(payload)) != set(columns):
        raise ValueError("Unexpected sales settings")
    selects = [extra.get(c, "v."+c) for c in columns]
    additional = [c for c in extra if c not in columns]
    selects.extend(extra[c] for c in additional)
    return (f"INSERT INTO {table}({','.join(columns + additional)}) SELECT {','.join(selects)} "
            f"FROM json_populate_record(NULL::{table},{literal(payload)}::json) v {returning};")


def initialize(snapshot, reserved):
    if not snapshot["uid"] or not snapshot["groups"]:
        raise ValueError("No eligible supplier")
    statements = ["""
    BEGIN;
    SET LOCAL standard_conforming_strings=on;
    LOCK TABLE users,groups,accounts IN SHARE ROW EXCLUSIVE MODE;
    DO $guard$ BEGIN
      IF (SELECT count(*) FROM users)<>2 OR (SELECT count(*) FROM users WHERE role='admin')<>2
      OR EXISTS(SELECT FROM accounts) OR EXISTS(SELECT FROM api_keys) OR EXISTS(SELECT FROM usage_logs)
      OR EXISTS(SELECT FROM channels) OR EXISTS(SELECT FROM groups WHERE name NOT IN
          ('default','JP 100USD Daily Trial','JP 50USD Daily Weekly'))
      OR EXISTS(SELECT FROM redeem_codes WHERE status<>'unused' OR coalesce(notes,'') NOT IN
          ('JP seed: 100 USD daily trial card','JP seed: 50 USD daily weekly card'))
      THEN RAISE EXCEPTION 'Not a fresh installation'; END IF;
    END $guard$;
    UPDATE redeem_codes SET status='disabled' WHERE notes LIKE 'JP seed:%';
    UPDATE subscription_plans SET for_sale=false WHERE group_id IN
      (SELECT id FROM groups WHERE name IN ('JP 100USD Daily Trial','JP 50USD Daily Weekly'));
    UPDATE groups SET status='disabled',deleted_at=now() WHERE deleted_at IS NULL;
    CREATE TABLE branch_supply(source_id bigint PRIMARY KEY,target_id bigint UNIQUE REFERENCES groups(id),
        operator_id bigint NOT NULL, key_id bigint UNIQUE,account_id bigint UNIQUE REFERENCES accounts(id));
    CREATE TABLE branch_reserved(email text PRIMARY KEY);
    CREATE FUNCTION branch_reserve_email() RETURNS trigger LANGUAGE plpgsql AS $reserve$
    BEGIN
      IF EXISTS(SELECT FROM branch_reserved WHERE email=lower(trim(NEW.email))) THEN
        RAISE unique_violation USING MESSAGE='Email unavailable';
      END IF;
      RETURN NEW;
    END $reserve$;
    CREATE TRIGGER branch_reserve_email BEFORE INSERT OR UPDATE OF email ON users
      FOR EACH ROW EXECUTE FUNCTION branch_reserve_email();
    INSERT INTO settings(key,value) VALUES ('site_name','Xiaoao'),('api_base_url','https://xiaoao.microedulab.com'),
        ('frontend_url','https://xiaoao.microedulab.com'),('registration_enabled','true'),('default_balance','0')
        ON CONFLICT (key) DO UPDATE SET value=excluded.value,updated_at=now();
    CREATE TEMP TABLE channel_map(src bigint PRIMARY KEY,dst bigint);
    CREATE TEMP TABLE price_map(src bigint PRIMARY KEY,dst bigint);
    """, f"INSERT INTO branch_reserved VALUES({literal(reserved)});"]
    for gid, _, rate, payload in snapshot["groups"]:
        sql = insert("groups", GROUP, payload, {"rate_multiplier": str(markup(rate))}, "RETURNING id")
        statements.append(f"WITH g AS ({sql[:-1]}) INSERT INTO branch_supply(source_id,target_id,operator_id) SELECT {int(gid)},id,{int(snapshot['uid'])} FROM g;")
    for cid, payload in snapshot["channels"]:
        sql = insert("channels", CHANNEL, payload, {}, "RETURNING id")
        statements.append(f"WITH c AS ({sql[:-1]}) INSERT INTO channel_map SELECT {int(cid)},id FROM c;")
    for cid, gid in snapshot["links"]:
        statements.append(f"INSERT INTO channel_groups(channel_id,group_id) SELECT dst,target_id FROM channel_map CROSS JOIN branch_supply WHERE src={int(cid)} AND source_id={int(gid)};")
    for pid, cid, payload in snapshot["prices"]:
        sql = insert("channel_model_pricing", PRICE, payload, {"channel_id":f"(SELECT dst FROM channel_map WHERE src={int(cid)})"}, "RETURNING id")
        statements.append(f"WITH p AS ({sql[:-1]}) INSERT INTO price_map SELECT {int(pid)},id FROM p;")
    for pid, payload in snapshot["tiers"]:
        statements.append(insert("channel_pricing_intervals", TIER, payload, {"pricing_id":f"(SELECT dst FROM price_map WHERE src={int(pid)})"}))
    statements.append("COMMIT;")
    return "\n".join(statements)
