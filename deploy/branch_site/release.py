"""HK only. Execute from a clean, pinned product checkout under worker.lock."""
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import sys
import time

from inputs import INPUTS, CONFIG, validate
from provision import (APP, MAIN, DOMAIN, ROOT, JOURNAL, LOCAL, admins, api, bootstrap_env, check,
                       pause, prepare, run, save, snapshot_for, sql, supply)

HERE = Path(__file__).resolve().parent
SOURCE = HERE.parent.parent
CADDY = Path("/etc/caddy/Caddyfile")
DONE = ROOT / "initialized.json"
PUBLIC = "https://"+DOMAIN
ROUTE = f"""
{DOMAIN} {{
    encode zstd gzip
    import /etc/caddy/hk-security-edge.caddy
    @dynamic not path /assets/* /chat-app/static/*
    header @dynamic Cache-Control "private, no-store"
    reverse_proxy 127.0.0.1:18080 {{
        header_up X-Real-IP {{client_ip}}
        header_up X-Forwarded-For {{client_ip}}
        header_up CF-Connecting-IP {{client_ip}}
        flush_interval -1
    }}
}}
"""


def compose(*args, variables=None):
    return run("docker","compose","--project-directory",str(ROOT),"-p",APP,
               "-f",str(ROOT/"compose.yaml"),*args,env=variables,timeout=600)


def digest(data):
    return hashlib.sha256(data).hexdigest()


IMAGE_8K_MIGRATION = {"253_group_image_price_8k.sql": "374502b6fb23349053fa71cb9ee73f51c6ea3f9d1544df1344cf5e374398579c"}
HK_033_MIGRATIONS = {'391_scheduled_probe_options.sql': '8d58fcc2349df5b466afcd0dc792e370078be479ec14bead644b7a07a3692dea', '254_allow_8k_image_usage.sql': 'aa4288638694b879398387c617dda47ef85def759a94a867ef1f720a23c2d479'}


def migrations(*, upgrading=False):
    expected = {p.name:digest(p.read_bytes().replace(b"\r\n",b"\n").strip())
                for p in (SOURCE/"backend/migrations").glob("*.sql")}
    actual = dict(line.split("|",1) for line in sql("SELECT filename,checksum FROM schema_migrations").splitlines())
    if upgrading and actual != expected:
        pending = {k:v for k,v in expected.items() if k not in actual}
        check(pending == HK_033_MIGRATIONS and IMAGE_8K_MIGRATION.items() <= actual.items()
              and {**actual, **pending} == expected,
              "Unexpected migration or checksum drift before upgrade")
    else:
        check(actual==expected and len(actual)>0,"Migration set or checksum mismatch")
    return len(actual)


def ready():
    for _ in range(100):
        try:
            if json.loads(run("curl","-fsS","--max-time","4",LOCAL+"/health"))["status"]=="ok":
                return
        except (ValueError,RuntimeError,KeyError):
            pass
        time.sleep(2)
    raise RuntimeError("Branch application not ready")


def asset_check(assets, url, local_tls=False):
    args = ["curl","-fsS","--max-time","15","--compressed","-H","Origin: "+PUBLIC]
    if local_tls:
        args += ["--resolve",DOMAIN+":443:127.0.0.1"]
    check(json.loads(run(*args,url+"/health"))["status"]=="ok","Health")
    page = run(*args,url+"/")
    refs = re.findall(r'(?:src|href)="(/assets/[\w./-]+\.(?:css|js))"',page)
    check(refs and any(r.endswith(".js") for r in refs),"Asset manifest")
    for ref in set(refs):
        asset = (assets/ref.lstrip("/")).resolve()
        check(asset.is_relative_to(assets.resolve()),"Invalid asset")
        result = subprocess.run([*args,url+ref],capture_output=True,timeout=20,check=True)
        check(result.stdout==asset.read_bytes(),"Asset mismatch "+ref)
    return len(set(refs))


def connect(assets):
    results = {"application":asset_check(assets,LOCAL)}
    for key,local in (("caddy",True),("public",False)):
        for attempt in range(30):
            try:
                results[key] = asset_check(assets,PUBLIC,local)
                break
            except Exception:
                if attempt==29:
                    raise
                time.sleep(4)
    return results


def caddy(content):
    candidate = CADDY.with_name("Caddyfile.branch-candidate")
    check(not candidate.exists(),"Review previous Caddy candidate")
    save(candidate,content)
    shutil.copystat(CADDY,candidate)
    os.chown(candidate,CADDY.stat().st_uid,CADDY.stat().st_gid)
    run("caddy","validate","--config",str(candidate),"--adapter","caddyfile")
    os.replace(candidate,CADDY)
    run("systemctl","reload","caddy")


def build(sha,audit):
    image = "sub2api:branch-"+sha
    tool = "sub2api:issuer-"+sha
    common = ["docker","build","--build-arg","VITE_BRANCH_SITE=true","--build-arg","COMMIT="+sha,
              "--build-arg","VERSION="+sha,"--label","org.opencontainers.image.revision="+sha]
    with (audit/"build.log").open("w") as log:
        for flags in (["-t",image],["--target","branch-issuer","-t",tool],
                      ["--target","frontend-assets","--output","type=local,dest="+str(audit/"assets")]):
            subprocess.run([*common,*flags,str(SOURCE)],stdout=log,stderr=subprocess.STDOUT,
                           check=True,timeout=3600)
    return image,tool


def verify_image(sha):
    check(run("docker","inspect","--format",'{{index .Config.Labels "org.opencontainers.image.revision"}}',APP)==sha,
          "Wrong container SHA")
    version = subprocess.run(["docker","exec",APP,"/app/sub2api","-version"],capture_output=True,text=True,check=True)
    check(sha in version.stdout+version.stderr,"Wrong binary SHA")
    check(run("docker","port",APP,"8080")=="127.0.0.1:18080","Port exposure")
    check(run("docker","exec",APP+"-redis","redis-cli","ping")=="PONG","Redis health")


def ledger(site, ceiling=None):
    if ceiling is None:
        ceiling = int(sql("SELECT coalesce(max(id),0) FROM usage_logs WHERE created_at<now()-interval '48 hours'",site))
    # A fixed window of settled entries, unaffected by new requests.
    rows = sql(f"""SELECT id, actual_cost, input_tokens, output_tokens, billing_type
                   FROM usage_logs WHERE id<={int(ceiling)} ORDER BY id DESC LIMIT 2048""",site)
    return ceiling,digest(rows.encode())


def backup(audit, name):
    path = audit/(name+".dump")
    with path.open("xb") as f:
        subprocess.run(["docker","exec",APP+"-postgres","pg_dump","-Fc","-U","sub2api","sub2api"],
                       stdout=f,stderr=subprocess.DEVNULL,check=True)
    with path.open("rb") as f:
        subprocess.run(["docker","exec","-i",APP+"-postgres","pg_restore","-l"],
                       stdin=f,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,check=True)


def main(sha):
    os.umask(0o077)
    os.chdir(SOURCE)
    check(not os.geteuid() and "100.101.74.124" in run("tailscale","ip","-4").split(),"Wrong host")
    check(re.fullmatch("[0-9a-f]{40}",sha) and run("git","rev-parse","HEAD")==sha
          and run("git","rev-parse","origin/main")==sha and not run("git","status","--porcelain"),
          "Require clean merged checkout")
    check(run("git","rev-parse","HEAD:chat-demo")==run("git","-C","chat-demo","rev-parse","HEAD"),
          "Chat fork mismatch")
    audit = SOURCE.parent/("audit-"+str(time.time_ns()))
    check(audit.is_relative_to(Path("/opt/sub2api-branch-deploy")),"Unapproved release path")
    audit.mkdir(mode=0o700)
    print("audit",audit,flush=True)
    original = CADDY.read_text()
    first = not DONE.exists()
    main_id = run("docker","inspect","-f","{{.Id}}",MAIN)
    baseline = {site:ledger(site) for site in ([MAIN] if first else [MAIN, APP])}
    if first:
        check(DOMAIN not in original and INPUTS.stat().st_uid==0 and INPUTS.stat().st_mode & 0o077==0,
              "Check private inputs or existing route")
        values = json.loads(INPUTS.read_text())
        validate(values)
        snapshot_for(values)
        if not ROOT.exists():
            check(not run("ss","-Htln","sport = :18080"),"Port occupied")
            ROOT.mkdir(mode=0o700)
            save(ROOT/"owner","sub2api-branch\n")
    else:
        check(ROUTE in original and (ROOT/"data/.installed").exists(),"Existing deployment mismatch")
        previous = (ROOT/".env").read_text()
        old_compose = (ROOT/"compose.yaml").read_text()
        save(audit/"previous.env",previous)
        save(audit/"previous.yaml",old_compose)
        migrations(upgrading=True)  # Only the reviewed nullable column can be pending.
        backup(audit,"before")
    check(not ROOT.is_symlink() and (ROOT/"owner").read_text().strip()==APP,"Directory mismatch")
    check(run("curl","-fsS","http://127.0.0.1:8080/health"),"Main health")
    save(audit/"Caddyfile.before",original)
    print("building",sha,flush=True)
    image,tool = build(sha,audit)
    print("build OK",flush=True)
    if not (ROOT/".env").exists():
        check(first and not (ROOT/"postgres").exists(),"Existing database")
        if not (ROOT/"logs").exists():
            (ROOT/"logs").mkdir(mode=0o750)
            os.chown(ROOT/"logs", 1000, 1000)
        config = {k+"_SECRET":secrets.token_hex(32) for k in ("DB","REDIS","TOTP","JWT","ATREST")}
        save(ROOT/"redis.conf","appendonly yes\nrequirepass "+config["REDIS_SECRET"]+"\n")
        os.chmod(ROOT/"redis.conf",0o644)  # Inside the root-only deployment directory.
        save(ROOT/".env","".join(k+"="+v+"\n" for k,v in config.items()))
    env = (ROOT/".env").read_text()
    env = re.sub(r"(?m)^APP_IMAGE=.*\n?", "",env)+"APP_IMAGE="+image+"\n"
    save(ROOT/".env",env)
    save(ROOT/"compose.yaml",(HERE/"compose.yaml").read_text())
    state = None
    started = False
    routed = False
    try:
        if first:
            compose("up","-d","--wait","postgres","redis")
            if not (ROOT/"data/.installed").exists():
                check(sql("SELECT to_regclass('public.users') IS NULL")=="t","Inspect partial bootstrap")
                compose("up","-d","--no-deps","app",
                        variables=bootstrap_env(values))
                ready()
        compose("up","-d","--no-deps","app")
        ready()
        verify_image(sha)
        count = migrations()
        print("migrations",count,flush=True)
        if first:
            state = prepare(values)
            compose("restart","app")
            ready()
            admins(values)
            check(api("settings/public")["registration_enabled"] is True, "Registration")
            print("admins verified",flush=True)
            started = True
            report = supply(values,state,tool)
            save(audit/"supply.json",json.dumps(report,indent=2))
            compose("restart","app")
            ready()
            check(int(sql("SELECT count(*) FROM groups WHERE status='active' AND deleted_at IS NULL"))==len(report),"Missing groups")
            backup(audit,"initial")
            print("supply verified",len(report),flush=True)
            check(CADDY.read_text()==original,"Concurrent Caddy edit")
            routed = True
            caddy(original+ROUTE)
        health = connect(audit/"assets")
        check(main_id==run("docker","inspect","-f","{{.Id}}",MAIN),"Main container changed")
        run("curl","-fsS","http://127.0.0.1:8080/health")
        check(migrations()==count,"Migration drift")
        for site,(ceiling, fingerprint) in baseline.items():
            check(ledger(site,ceiling)[1]==fingerprint,"Ledger sample changed")
        save(audit/"ledger.json",json.dumps(baseline))
        result = dict(sha=sha,migrations=count,assets=health,first_install=first)
        save(audit/"result.json",json.dumps(result))
        if first:
            save(DONE,json.dumps(result))
        print(json.dumps(result),flush=True)
    except Exception:
        if first:
            try:
                if routed and CADDY.read_text()==original+ROUTE:
                    caddy(original)
            finally:
                if started:
                    pause(values,state,tool)
        else:
            save(ROOT/".env",previous)
            save(ROOT/"compose.yaml",old_compose)
            compose("up","-d","--no-deps","app")
            ready()
            migrations(upgrading=True)  # An applied nullable column survives app rollback.
        raise
    if first:
        JOURNAL.unlink()
        INPUTS.unlink()


if __name__=="__main__":
    try:
        main(sys.argv[1])
    except Exception as exc:
        # Keep the exception site and sanitized diagnostic, never payloads or tokens.
        import traceback
        for frame in traceback.extract_tb(exc.__traceback__):
            print(Path(frame.filename).name,frame.lineno,frame.name,file=sys.stderr)
        sys.exit(str(exc) if isinstance(exc,RuntimeError) else type(exc).__name__)
