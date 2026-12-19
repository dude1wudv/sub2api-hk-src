"""First-install helpers. Run only on HK via release.py under the shared lock."""
from http.client import HTTPConnection
import json
import os
from pathlib import Path
import secrets
import subprocess
import tempfile
from urllib.request import build_opener, ProxyHandler, Request
from urllib.error import HTTPError

from catalog import initialize, literal, markup, source_query
from inputs import CONFIG

ROOT = Path("/opt/sub2api-branch")
APP = "sub2api-branch"
MAIN = "sub2api"
LOCAL = "http://127.0.0.1:18080"
JOURNAL = CONFIG / "supply.pending"
OPERATOR = CONFIG / "operator-password"
DOMAIN = "xiaoao.microedulab.com"


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def save(path, content):
    with tempfile.NamedTemporaryFile(mode="w", dir=path.parent, delete=False) as f:
        f.write(content)
        f.flush()
        os.fsync(f.fileno())
    os.replace(f.name, path)


def run(*args, data="", env=None, timeout=120):
    result = subprocess.run(args, input=data, text=True, capture_output=True,
                            timeout=timeout, env=env)
    # Do not echo stderr from databases, environment, account APIs or key operations.
    if result.returncode:
        raise RuntimeError(f"{args[0]} {args[1]} failed ({result.returncode})")
    return result.stdout.strip()


def sql(query, site=APP):
    if site == MAIN:
        query = "BEGIN READ ONLY; SET LOCAL statement_timeout='15s';\n" + query.rstrip().removesuffix(";") + "\n;\nCOMMIT;"
    return run("docker", "exec", "-i", site+"-postgres", "psql", "-X", "-qAt", "-v",
               "ON_ERROR_STOP=1", "-U", "sub2api", "-d", "sub2api", data=query)


def api(path, token=None, body=None):
    req = Request(LOCAL+"/api/v1/"+path, headers={"Content-Type": "application/json"})
    if token:
        req.add_header("Authorization", "Bearer "+token)
    if body is not None:
        req.data = json.dumps(body).encode()
    try:
        with build_opener(ProxyHandler({})).open(req, timeout=15) as response:
            result = json.load(response)
    except HTTPError as err:
        raise RuntimeError(f"API {path} HTTP {err.code}") from None
    check(result.get("code") == 0, "Rejected API call "+path)
    return result["data"]


def admin(email, password):
    auth = api("auth/login", body={"email":email, "password":password})
    token = auth["access_token"]
    profile = api("auth/me", token)
    check(profile["role"]=="admin" and profile["email"].lower()==email and
          float(profile["balance"])==0, "Admin identity mismatch")
    api("admin/users?page_size=1", token)
    return token


def admins(values):
    owner = admin(values["owner"], values["password"])
    email = values["operator"]
    exists = sql("SELECT count(*) FROM users WHERE lower(email)="+literal(email))
    if not OPERATOR.exists():
        check(exists=="0", "Operator identity conflict")
        save(OPERATOR, secrets.token_urlsafe(27)+"\n")
    password = OPERATOR.read_text().strip()
    if exists=="0":
        api("admin/users", owner, {"email":email, "password":password, "role":"admin",
                                   "balance":0, "concurrency":5})
    operator = admin(email, password)
    check(sql("SELECT count(*) FROM users")=="2", "Unexpected branch users")
    for token in (owner, operator):
        for kind in ("usage","billing","redemption","order"):
            check(api("branch-history?kind="+kind, token)["total"]==0, "History not empty")
    return owner


def issuer(image, action, email, uid, gid, target, secret, slots, cost):
    site = APP if action=="attach" else MAIN
    # Reuse the matching application's DNS namespace and mounted config, read-only.
    variables = json.loads(run("docker","inspect","--format","{{json .Config.Env}}",site))
    allowed = ("DATABASE_", "REDIS_", "API_KEY_CREATE_", "TOTP_", "SUB2API_ATREST_", "JWT_SECRET", "BRANCH_SITE")
    env = os.environ.copy()
    flags = []
    for value in variables:
        k, v = value.split("=",1)
        if k.startswith(allowed):
            env[k] = v
            flags.extend(["-e", k])
    request = dict(Action=action,Email=email,UserID=uid,GroupID=gid,Secret=secret,
                   TargetID=target,Concurrency=slots,Cost=float(cost))
    result = run("docker","run","--rm","-i","--read-only","--network","container:"+site,
                 "--volumes-from",site+":ro", *flags, image, data=json.dumps(request), env=env)
    return int(result.splitlines()[-1])


def snapshot_for(values):
    result = json.loads(sql(source_query(values["operator"]), MAIN))
    check(result["uid"] and result["groups"] and not result["excluded"], "Review excluded groups")
    return result


def prepare(values):
    if not JOURNAL.exists():
        check(sql("SELECT to_regclass('public.branch_supply') IS NULL")=="t",
              "Lost first-install journal. Do not issue duplicate keys.")
        snapshot = snapshot_for(values)
        state = {"snapshot":snapshot, "secrets":{str(g[0]):"sk-"+secrets.token_hex(32)
                                                for g in snapshot["groups"]}}
        save(JOURNAL, json.dumps(state))
    state = json.loads(JOURNAL.read_text())
    snapshot = state["snapshot"]
    if sql("SELECT to_regclass('public.branch_supply') IS NULL")=="t":
        sql(initialize(snapshot,values["reserved"]))
    check(sql("SELECT count(*) FROM branch_reserved WHERE email="+literal(values["reserved"]))=="1",
          "Reservation mismatch")
    return state


def check_local_usage(secret):
    # No model call, redirect, proxy or credentials outside the HK loopback.
    connection = HTTPConnection("127.0.0.1", 8080, timeout=15)
    try:
        connection.request("GET", "/v1/usage?days=1", headers={"Authorization":"Bearer "+secret})
        response = connection.getresponse()
        check(response.status == 200 and isinstance(json.loads(response.read()), dict),
              "Supply key authentication failed")
    finally:
        connection.close()


def supply(values, state, image):
    s = state["snapshot"]
    uid = s["uid"]
    check(s == snapshot_for(values), "Source catalog changed during bootstrap")
    mapping = dict(tuple(map(int, line.split("|"))) for line in
                   sql("SELECT source_id,target_id FROM branch_supply").splitlines())
    check(len(mapping)==len(s["groups"]), "Group count mismatch")
    report = []
    for gid, platform, rate, _ in s["groups"]:
        target = mapping[gid]
        args = (values["operator"],uid,gid,target,state["secrets"][str(gid)],s["slots"],rate)
        kid = issuer(image,"issue",*args)
        check_local_usage(state["secrets"][str(gid)])
        aid = issuer(image,"attach",*args)
        check(kid>0 and aid>0, "Invalid key or account")
        updated = sql(f"""UPDATE branch_supply SET key_id={kid}, account_id={aid}
          WHERE source_id={gid} AND operator_id={uid} AND target_id={target}
          AND (key_id IS NULL OR key_id={kid}) AND (account_id IS NULL OR account_id={aid})
          RETURNING source_id""")
        check(updated==str(gid), "Mapping changed")
        verify = sql(f"""SELECT count(*) FROM branch_supply s JOIN groups g ON s.target_id=g.id
          JOIN account_groups ag ON ag.group_id=g.id AND ag.account_id=s.account_id
          JOIN accounts a ON a.id=ag.account_id WHERE s.source_id={gid}
          AND g.rate_multiplier={markup(rate)} AND g.platform=a.platform
          AND a.schedulable AND a.status='active' AND a.credentials_cipher IS NOT NULL
          AND NOT (a.credentials ? 'api_key') AND a.type='apikey'""")
        check(verify=="1", "Binding or price mismatch")
        report.append(dict(source=gid, platform=platform, price=rate, retail=str(markup(rate)),
                           group=target,account=aid,key_id=kid))
    counts = [len(s[k]) for k in ("groups","channels","prices","tiers")]
    actual = sql("""SELECT (SELECT count(*) FROM groups WHERE status='active' AND deleted_at IS NULL),
        (SELECT count(*) FROM channels),(SELECT count(*) FROM channel_model_pricing),
        (SELECT count(*) FROM channel_pricing_intervals),(SELECT count(*) FROM redeem_codes WHERE status='unused'),
        (SELECT count(*) FROM subscription_plans WHERE for_sale),(SELECT count(*) FROM usage_logs)""")
    check(list(map(int,actual.split("|")))==counts+[0,0,0],"Catalog or ledger mismatch")
    return report


def pause(values, state, image):
    s = state["snapshot"]
    errors = []
    for gid, _, rate, _ in s["groups"]:
        try:
            issuer(image,"pause",values["operator"],s["uid"],gid,0,
                   state["secrets"][str(gid)],s["slots"],rate)
        except Exception:
            errors.append(gid)
    check(not errors, "Review new key status in groups "+str(errors))
