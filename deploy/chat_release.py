"""HK-only, application-only chat releases. Evidence and backups never leave HK.

Automated acceptance (default) requires private, SHA256-pinned evidence:
  <release-dir>/acceptance-identity.json before deploy;
  <release-dir>/real-acceptance.json before verify.
Explicit user handoff requires --manual-acceptance on deploy and a private
manual-acceptance.json bound to this release. It leaves paid acceptance pending;
health checks never substitute for real authenticated model/billing evidence.
No credentials belong in evidence documents. All DB access below is read-only.
"""
import argparse
import datetime as dt
from decimal import Decimal
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import time
import urllib.parse

COMPOSE = Path('/opt/sub2api/docker-compose.yml')
RELEASES = Path('/opt/sub2api-deploy')
REMOTE = 'ssh://git@gh-sub2api-hk-src/dude1wudv/sub2api-hk-src.git'
DOMAINS = ('patrickapi.microedulab.com',)
MODEL = 'deepseek-v4.1-flash'
CHECKS = ('stream_saved', 'second_browser_cloud_history', 'edit_regenerate_branches',
          'stop_partial_no_duplicate_billing', 'manual_group_and_compact_picker',
          'capability_boundaries', 'login_and_iframe_security')
DOWNSTREAM_PORTAL_MIGRATION = '355_api_key_downstream_portal.sql'
DOWNSTREAM_ERROR_INDEX_MIGRATION = '356_add_ops_error_logs_api_key_time_index_notx.sql'
BILLING_USER_UNSETTLED_INDEX_MIGRATION = '363_billing_settlements_user_unsettled_index_notx.sql'
TEAMS_KEY_MIGRATION = '366_api_keys_team_id.sql'
ATREST_MIGRATION = '379_add_atrest_cipher_columns.sql'
API_KEY_HASH_MIGRATION = '380_' 'credential_hashes' '.sql'
REDEEM_HASH_MIGRATION = '381_redeem_code_hash_storage.sql'
SEALED_KEY_MIGRATION = '382_api_key_secrets.sql'
SUPPORT_TICKET_MIGRATION = '385_support_tickets.sql'
SUPPORT_TICKET_FLAG = 'SUPPORT_TICKETS_ENABLED='
CREDENTIAL_MIGRATIONS = {ATREST_MIGRATION, API_KEY_HASH_MIGRATION, REDEEM_HASH_MIGRATION, SEALED_KEY_MIGRATION}
APPROVED_AUXILIARY_MIGRATIONS = {
    '344_chat_auxiliary.sql': '9c05163ca0ff988bf29c021773f29e1215e778bb544785988597aa47c2113ffd',
    '350_external_quality_gpt62_models.sql': '8db623f7bff869489817faa77be39790ba7aa4a2f8071519ba2588e2b1eb0003',
    '351_charity_pool.sql': 'c4ae06dc27a694e45fc5e38126c418809e7e21685031467e3ff1857d348c3535',
    '352_channel_monitor_v2_cache_outlier_filter.sql': '9816a26a04d673d4e88faccd11d6db514f5f1583178b46c5fd80e38f3b84adbb',
    '353_group_daily_reset_mode.sql': '5b8a1a356068ef8aafb76cd4001c7a68f55840f6d98f2d10b0465b486d26b2e8',
    '354_group_grok_moderation_refusal_price.sql': 'db2d3a84db5f23d6a54bc20c484289ff6400fc70ea8d68642de6daf4ca3cb545',
    DOWNSTREAM_PORTAL_MIGRATION: 'f341c08a5d573fcf3b68f7d83559c5a1ff132de435933848297e5a0ed433ef6c',
    DOWNSTREAM_ERROR_INDEX_MIGRATION: '4ede098d15e27ab4902d6077716e6f6ae62827e9af9a568ce55931745b07c183',
    '357_charity_group_responses_only.sql': '1a6f64e1b760abed5b25365033e5b0a78bb6c81f60f2f0960a7bebfdc08207e6',
    '358_charity_github_accounts.sql': 'c6b47f9db7800fc495494968b89dcb8bbd15a4654362aa3dc70aa5a2ab733368',
    '359_user_bark_notify.sql': '5ded5dd8f7048197ffa6f597a8f7d163f90b6f58d0ffeadd741b7f3dfdb6b265',
    '360_user_personal_api_keys.sql': 'd84b838dfd2e32d6622743189f4cf4aaa0102f68dabdc08d1eb456b44c032136',
    '361_user_group_watch_subscriptions.sql': '29f7c355276b35eb21455779e082510da4746f6bd12628ea71bc4b8e22614356',
    '362_billing_balance_settlements.sql': '823eca88c0e87c7e2490df79304915de12b382b99c8ab3930b815c8d187328d4',
    BILLING_USER_UNSETTLED_INDEX_MIGRATION: '5843965a54ad0aebfe448f1b1451c6a6a40e82698c1892518c05e54a2aa66d0b',
    '364_live_balance_adjustment_outbox.sql': 'fc15fe07569a2addcd7ee9966e64ef1c7157e8e882e11ee6a040b3c00db81c08',
    '365_teams_core_tables.sql': 'e3f53e2be825953f4a4a29247ddd0346e5833726c36ba136c032cb5088f8fe74',
    TEAMS_KEY_MIGRATION: '7521e14cbd4a785251f9d2814378ab386febc4fa8298133898fe0dfa0ba54621',
    '367_api_keys_team_id_index_notx.sql': '922e008cd89b0de671820cc0882bb4b1f8979c2a15139c727b8bd8a64e7464c6',
    '368_usage_logs_team_id.sql': 'ac61164a56bf038e446ea000fdcb52bffc95fc8f9bd8a5b3fe7f448a685487b5',
    '369_usage_logs_team_created_index_notx.sql': '0d493b5374fe6c80a7d1a27ce0080e11c8dc8f6faaeeb06cbd2c2a9e2ad8632b',
    '370_billing_settlements_team_id.sql': '275d42cb08d2b1d7309358f069a6d578df771b51d7d777425f82204d79e246b3',
    '371_billing_settlements_team_unsettled_index_notx.sql': 'fc91cc6c235305e7566ddffb4bfd32fc91dc56b13e5e30e869d09546716b3229',
    '372_batch_image_jobs_team_id.sql': '93363d972176ff937d60605aa6fabac0ab46da9639660489f53e0fa03897f830',
    '373_batch_image_jobs_team_id_index_notx.sql': '6b69dbc7f446846cbe51af0d4d71b9617d0764d94130137b83cc2ae575f0fc2d',
    '374_team_live_balance_outbox.sql': '7cf175c7e4a70f0fb482a61b7979df89ad5773f7385249a4912a07cca91267e1',
    '375_usage_dashboard_dimension_rollups.sql': 'dcd101c6eb4480b20dd9673749ae5911f169555b2c9fe3a06bcb94bd847ed5a3',
    '376_cmv2_hist_rollup_global_bucket_index_notx.sql': '31e896330bef532656a08aed8647e45ad34c309486cc1c64df08cdaca713a9ad',
    '377_drop_usage_logs_request_id_trgm_indexes_notx.sql': '49d8ebe4aece332db33bc908bfda2c5d15957dae584a3d64b3f3c8fa5c515285',
    '378_security_penalties.sql': 'c4ea41cdd348ae6ee27266632038548708d0626c0e2e3faabbeff9069688daa1',
    ATREST_MIGRATION: 'bac5d99a3b2be502e4f5b1db96affe116873ef7c0432dbe210c03fa9ff2117a5',
    API_KEY_HASH_MIGRATION: '0a8cbb6ed6ce35a9954cdb7ba98bca702a7c0985274f968253a1d221c4f42859',
    '381_redeem_code_hash_storage.sql': '35e644a71d8cdb5e656a65248418d354504d28d0078a8c4dc7e04ca78ad304c2',
    '382_api_key_secrets.sql': 'ec1c8bd00ea3cf3f5b1a2b4edd27bd98bb9531cf2902bba2d5e2655925d532a6',
    '383_api_key_secret_auth_factor.sql': 'c064ff25b3804dcced9939b4a002bedf1deacfc463f2d021df987028060bfb19',
    '384_user_security_preferences.sql': 'e664b31ea4215e36e98fc12348abbf9437fbb8816d3deeec51b7d3540c400f4f',
    SUPPORT_TICKET_MIGRATION: '6039d63073a475a302adf919a86cc3966a35af86524638050cc4accf58fb6d95',
    '386_external_quality_gpt_groups.sql': 'c9e9f11c7e5ecf435dc2149ed043cde959a42397e8134856fb9fc6ebd0e349b5',
    '392_external_quality_signals.sql': '4ed91300096c7b52ecda334fc5210a89cf2faad751197f2d78869b524ab73151',
    '387_external_quality_gpt63_astra.sql': 'e845ccba63a51908125b97d951480330a13a6499fa85d68651619e808389aea5',
    '388_usage_zero_output_evidence.sql': '7dfaacbbe8c5536e9a63813d5218973fcdcc52fff426e8100a64406221814744',
    '389_usage_upstream_timing.sql': 'f80ce251c04d6e130c070533913d8a9646c186d31f5bdcea150a9ecbbfe33a39',
    '390_ollama_cloud_channel_monitor_provider.sql': '6d5c11e66f256cda8bd9faa0ae57cf30f06f62beb9341490a54e81e93c81cf5c',
}


def require(ok, message):
    if not ok:
        raise RuntimeError(message)


def now():
    return dt.datetime.now(dt.timezone.utc)


def timestamp(value):
    result = dt.datetime.fromisoformat(value.replace('Z', '+00:00'))
    require(result.tzinfo is not None, 'Evidence timestamp must have a timezone')
    return result


def digest(data):
    return hashlib.sha256(data).hexdigest()


def file_digest(path):
    checksum = hashlib.sha256()
    with path.open('rb') as source:
        for block in iter(lambda: source.read(1024 * 1024), b''):
            checksum.update(block)
    return checksum.hexdigest()


def atomic_write(path, data):
    tmp = path.with_name(path.name + '.tmp')
    with tmp.open('wb') as out:
        os.chmod(tmp, 0o600)
        out.write(data if isinstance(data, bytes) else data.encode())
        out.flush()
        os.fsync(out.fileno())
    os.replace(tmp, path)


def migration_checksum(data):
    # Docker canonicalizes CRLF; Go's migration runner hashes TrimSpace(content).
    return digest(data.replace(b'\r\n', b'\n').decode().strip().encode())


IMAGE_8K_MIGRATION = {'253_group_image_price_8k.sql': '374502b6fb23349053fa71cb9ee73f51c6ea3f9d1544df1344cf5e374398579c'}
HK_033_MIGRATIONS = {'391_scheduled_probe_options.sql': '8d58fcc2349df5b466afcd0dc792e370078be479ec14bead644b7a07a3692dea', '254_allow_8k_image_usage.sql': 'aa4288638694b879398387c617dda47ef85def759a94a867ef1f720a23c2d479'}


def migration_allowlist(before, candidate):
    require(all(candidate.get(name) == checksum for name, checksum in before.items()),
            'Existing migration source removed or changed')
    added = {name: value for name, value in candidate.items() if name not in before}
    # Upstream uses a separate sequence below the HK prefix range.
    if added.keys() & HK_033_MIGRATIONS.keys():
        require(added == HK_033_MIGRATIONS and IMAGE_8K_MIGRATION.items() <= before.items(),
                'Unexpected 8K usage constraint migration or baseline')
        return added
    if added.keys() & IMAGE_8K_MIGRATION.keys():
        require(added == IMAGE_8K_MIGRATION and '252_channel_pricing_ultrafast_multiplier.sql' in before,
                'Unexpected upstream image pricing migration or baseline')
        return added
    prefixes_before = []
    for name in before:
        prefix = re.match(r'^(\d+)[A-Za-z]*_', name)
        require(prefix is not None, 'Unsupported migration filename: ' + name)
        prefixes_before.append(int(prefix.group(1)))
    maximum = max(prefixes_before, default=0)
    require(bool(added) or any(re.fullmatch(r'\d+_user_chat\.sql', name) for name in before),
            'Initial chat release must contain an appended chat migration')
    require(all(re.fullmatch(r'\d+_user_chat\.sql', name) or
                (name in APPROVED_AUXILIARY_MIGRATIONS and APPROVED_AUXILIARY_MIGRATIONS[name] == checksum)
                for name, checksum in added.items()), 'Only append-only chat migrations with approved auxiliary checksums may be introduced')
    prefixes = sorted(int(name.split('_')[0]) for name in added)
    require(prefixes == list(range(maximum + 1, maximum + 1 + len(added))), 'Chat migrations must use consecutive new prefixes')
    return added


def verify_migrations(before, after, allowed):
    require(all(after.get(name) == value for name, value in before.items()), 'Existing migration checksum changed')
    require(all(name not in before or before[name] == value for name, value in allowed.items()), 'Previously applied chat migration checksum changed')
    added = {name: value for name, value in after.items() if name not in before}
    pending = {name: value for name, value in allowed.items() if name not in before}
    require(added == pending, 'Applied migrations differ from the exact manifest allowlist')
    return added


def verify_history(before, after, days, at, *, allow_newly_visible=False):
    newly_visible = after.keys() - before.keys()
    require(allow_newly_visible or not newly_visible, 'Unexpected historical billing row')
    require(all(before[key] == after[key] for key in before.keys() & after.keys()), 'Historical billing row changed')
    removed = before.keys() - after.keys()
    boundary = at - dt.timedelta(days=days)
    require(not removed or (days > 0 and all(timestamp(before[key]['created_at']) < boundary for key in removed)),
            'Unexpired historical billing row disappeared')
    return {'unchanged_retained_rows': len(before.keys() & after.keys()), 'expired_rows_removed': len(removed),
            'newly_visible_rows': len(newly_visible),
            'retention_days': days, 'expiration_cutoff': boundary.isoformat()}


def replace_application_image(text, image):
    # Do not parse/re-serialize the rest of Compose, including interpolation/comments.
    lines = text.splitlines(keepends=True)
    in_services = False
    in_app = False
    service_indent = None
    matches = []
    for index, line in enumerate(lines):
        if re.fullmatch(r'services:\s*(?:#.*)?\n?', line):
            in_services = True
            continue
        if not in_services or not line.strip() or line.lstrip().startswith('#'):
            continue
        indent = len(line) - len(line.lstrip())
        if indent == 0:
            in_services = False
            in_app = False
            continue
        if re.match(r'^\s+sub2api:\s*(?:#.*)?$', line.rstrip()):
            in_app = True
            service_indent = indent
            continue
        if in_app and indent <= service_indent:
            in_app = False
        if in_app and re.match(r'^\s+image:\s*', line):
            matches.append(index)
    require(len(matches) == 1, 'Compose must contain exactly one sub2api image field')
    index = matches[0]
    prefix = re.match(r'^(\s+image:\s*)', lines[index]).group(1)
    comment = re.search(r'\s+#.*', lines[index].rstrip())
    lines[index] = prefix + image + (comment.group(0) if comment else '') + '\n'
    return ''.join(lines)


def runtime_fingerprint(container, *, ignore_env_prefix=None):
    config = container['HostConfig']
    env = sorted(value for value in container['Config']['Env']
                 if ignore_env_prefix is None or not value.startswith(ignore_env_prefix))
    return {'env': digest(json.dumps(env).encode()),
            'mounts': container['Mounts'], 'networks': sorted(container['NetworkSettings']['Networks']),
            'host': {key: config.get(key) for key in ('PortBindings', 'Memory', 'MemorySwap', 'NanoCpus',
                     'CpuQuota', 'CpuPeriod', 'CpusetCpus', 'PidsLimit', 'RestartPolicy', 'SecurityOpt',
                     'CapDrop', 'CapAdd', 'ReadonlyRootfs', 'Ulimits', 'LogConfig')}}


def verify_runtime_configuration(before, after, migrations):
    ignore_env_prefix = None
    if SUPPORT_TICKET_MIGRATION in migrations:
        before_flag = [value for value in before['Config']['Env'] if value.startswith(SUPPORT_TICKET_FLAG)]
        after_flag = [value for value in after['Config']['Env'] if value.startswith(SUPPORT_TICKET_FLAG)]
        if before_flag in ([], [SUPPORT_TICKET_FLAG + 'false']) and after_flag == [SUPPORT_TICKET_FLAG + 'true']:
            ignore_env_prefix = SUPPORT_TICKET_FLAG
    require(runtime_fingerprint(before, ignore_env_prefix=ignore_env_prefix) ==
            runtime_fingerprint(after, ignore_env_prefix=ignore_env_prefix),
            'Application runtime/resource configuration changed')


def verify_other_containers(before, after):
    require(set(before) - {'sub2api'} == set(after) - {'sub2api'}, 'Other container inventory changed')
    for name, value in before.items():
        if name == 'sub2api':
            continue
        other = after[name]
        require((value['Id'], value['State']['StartedAt'], value['RestartCount']) ==
                (other['Id'], other['State']['StartedAt'], other['RestartCount']),
                'Unrelated container identity/start/restart changed: ' + name)


class Release:
    # Existing entrypoints retain their strict evidence contract. Upstream
    # releases explicitly allow sequence IDs allocated before the snapshot but
    # committed later, while protecting every row actually observed before it.
    allow_newly_visible_billing_rows = False

    def __init__(self, sha, expected):
        self.sha, self.expected = sha, expected
        self.base = RELEASES / ('chat-' + sha)
        self.base.mkdir(mode=0o700, parents=True, exist_ok=True)
        os.chmod(self.base, 0o700)
        self.audit = self.base / 'audit'
        self.audit.mkdir(mode=0o700, exist_ok=True)
        os.chmod(self.audit, 0o700)
        self.src = self.base / 'source'
        self.manifest_path = self.base / 'manifest.json'
        self.command_index = 0
        self.manifest = None

    def save(self, name, value):
        atomic_write(self.audit / name, json.dumps(value, ensure_ascii=False, indent=2) + '\n')

    def persist(self):
        atomic_write(self.manifest_path, json.dumps(self.manifest, indent=2) + '\n')

    def load(self):
        self.manifest = json.loads(self.manifest_path.read_text())
        require(self.manifest['sha'] == self.sha and self.manifest['expected_current_sha'] == self.expected,
                'Manifest release/baseline mismatch')
        require(self.manifest['script_sha256'] == file_digest(Path(__file__)), 'Release script changed between phases')

    def run(self, args, *, cwd=None, data=None):
        # Never propagate workstation proxy settings to HK's Git/Docker/network.
        env = {key: value for key, value in os.environ.items() if key.lower() not in
               ('http_proxy', 'https_proxy', 'all_proxy')}
        env['GIT_TERMINAL_PROMPT'] = '0'
        result = subprocess.run(args, cwd=cwd, env=env, input=data, capture_output=True)
        self.command_index += 1
        log = self.audit / f'command-{time.time_ns()}-{self.command_index}.log'
        atomic_write(log, result.stdout + b'\n' + result.stderr)
        require(result.returncode == 0, 'Command failed; private evidence: ' + str(log))
        return result.stdout.decode().strip()

    def inspect(self, name):
        return json.loads(self.run(['docker', 'inspect', name]))[0]

    def containers(self):
        return {name: self.inspect(name) for name in self.run(['docker', 'ps', '-a', '--format', '{{.Names}}']).splitlines()}

    def pg_command(self, command):
        pg = self.inspect('sub2api-postgres')
        env = dict(item.split('=', 1) for item in pg['Config']['Env'] if '=' in item)
        user = env.get('POSTGRES_USER', 'postgres')
        return ['docker', 'exec', 'sub2api-postgres', command, '-U', user, '-d', env.get('POSTGRES_DB', user)]

    def sql(self, statement):
        return self.run(self.pg_command('psql') + ['-X', '-v', 'ON_ERROR_STOP=1', '-Atc', statement])

    def rows(self, statement):
        return [json.loads(line) for line in self.sql(statement).splitlines()]

    def migrations(self):
        return dict(line.split('|', 1) for line in self.sql('SELECT filename, checksum FROM schema_migrations ORDER BY filename').splitlines())

    def guard_migration_indexes(self, migrations):
        indexes = (
            (DOWNSTREAM_ERROR_INDEX_MIGRATION, 'idx_ops_error_logs_api_key_time', 'ops_error_logs'),
            (BILLING_USER_UNSETTLED_INDEX_MIGRATION,
             'idx_billing_balance_settlements_user_unsettled', 'billing_balance_settlements'),
            ('373_batch_image_jobs_team_id_index_notx.sql',
             'idx_batch_image_jobs_team_id', 'batch_image_jobs'),
            ('371_billing_settlements_team_unsettled_index_notx.sql',
             'idx_billing_balance_settlements_team_unsettled', 'billing_balance_settlements'),
            ('369_usage_logs_team_created_index_notx.sql',
             'idx_usage_logs_team_created', 'usage_logs'),
            ('367_api_keys_team_id_index_notx.sql',
             'idx_api_keys_team_id_created_at', 'api_keys'),
        )
        for migration, index, table in indexes:
            if migration in migrations:
                require(self.sql(
                    "SELECT EXISTS (SELECT 1 FROM pg_index WHERE "
                    f"indexrelid = to_regclass('{index}') "
                    f"AND indrelid = to_regclass('{table}') AND indisvalid)"
                ) == 't', f'Index {index} is missing or invalid')

    def guard_downstream_rollback(self):
        if DOWNSTREAM_PORTAL_MIGRATION in self.migrations():
            require(self.sql(
                'SELECT EXISTS (SELECT 1 FROM api_keys WHERE deleted_at IS NULL '
                'AND (downstream_enabled OR downstream_slug IS NOT NULL))'
            ) == 'f', 'Enabled or previously shared downstream API keys require an image that protects direct usage lookup')

    def guard_teams_rollback(self):
        if TEAMS_KEY_MIGRATION in self.migrations():
            require(self.sql(
                "SELECT EXISTS (SELECT 1 FROM api_keys WHERE team_id IS NOT NULL "
                "AND deleted_at IS NULL AND status IN ('active', 'expired', 'quota_exhausted'))"
            ) == 'f', 'Issued team API keys require an image that enforces team wallet isolation')

    def guard_credential_rollback(self, candidate_migrations):
        applied = self.migrations().keys() & candidate_migrations
        checks = {
            ATREST_MIGRATION: (
                "EXISTS (SELECT 1 FROM accounts WHERE credentials_cipher <> '') OR "
                "EXISTS (SELECT 1 FROM proxies WHERE password_cipher <> '') OR "
                "EXISTS (SELECT 1 FROM api_keys WHERE key_cipher <> '') OR "
                "EXISTS (SELECT 1 FROM settings WHERE value LIKE 'enc:v2:%')",
                'Encrypted credentials require an image with at-rest support',
            ),
            API_KEY_HASH_MIGRATION: (
                "EXISTS (SELECT 1 FROM api_keys WHERE deleted_at IS NULL "
                "AND key_hash IS NOT NULL AND COALESCE(key, '') = '')",
                'Hash-only API keys require an image with hash authentication',
            ),
            REDEEM_HASH_MIGRATION: (
                "EXISTS (SELECT 1 FROM redeem_codes WHERE code_hash IS NOT NULL AND COALESCE(code, '') = '')",
                'Hash-only redeem codes require an image with hash lookup',
            ),
            SEALED_KEY_MIGRATION: (
                'EXISTS (SELECT 1 FROM api_key_secrets)',
                'Sealed API keys require an image that maintains sealed key records',
            ),
        }
        for migration, (predicate, reason) in checks.items():
            if migration in applied:
                require(self.sql(f'SELECT {predicate}') == 'f', reason)

    def retention(self, app):
        runtime = dict(item.split('=', 1) for item in app['Config']['Env'] if '=' in item)
        value = self.sql("SELECT coalesce(value::jsonb->>'request_retention_days','') FROM settings WHERE key='ops_runtime_log_config'")
        value = value or runtime.get('DASHBOARD_AGGREGATION_RETENTION_USAGE_LOGS_DAYS')
        require(value is not None, 'Explicit runtime usage retention policy required')
        days = int(value)
        require(0 <= days <= 3650, 'Invalid retention days')
        return days

    def history(self, cutoff, filename):
        # Stream large billing tables; keep only id/time/hash, not raw prompts, in evidence.
        command = self.pg_command('psql') + ['-X', '-v', 'ON_ERROR_STOP=1', '-Atc',
                    f'SELECT to_jsonb(u)::text FROM usage_logs u WHERE id <= {int(cutoff)} ORDER BY id']
        rows = {}
        with (self.audit / (filename + '.stderr')).open('wb') as error:
            proc = subprocess.Popen(command, stdout=subprocess.PIPE, stderr=error)
            for line in proc.stdout:
                row = json.loads(line, parse_float=Decimal)
                # Forward migrations add nullable snapshots. An absent
                # column and its new NULL value have the same historical meaning.
                for column in ('chat_auxiliary_usage', 'downstream_rate_multiplier', 'downstream_cost',
                               'team_id', 'zero_output_evidence', 'upstream_first_byte_ms', 'downstream_write_ms'):
                    if row.get(column) is None:
                        row.pop(column, None)
                # PostgreSQL JSONB emits deterministic key order. Decimal repr
                # preserves every numeric digit and its type without float rounding.
                fingerprint = digest(repr(row).encode())
                rows[str(row['id'])] = {'created_at': row['created_at'], 'sha256': fingerprint}
            require(proc.wait() == 0, 'Historical billing fingerprint query failed')
        self.save(filename, rows)
        return rows

    def artifact(self, evidence):
        name, checksum = evidence['path'], evidence['sha256']
        require(isinstance(name, str) and not Path(name).is_absolute(), 'Evidence artifact must be relative')
        path = (self.base / name).resolve()
        require(path.is_relative_to(self.base.resolve()) and not path.is_symlink() and path.is_file(), 'Unsafe/missing evidence artifact')
        require(re.fullmatch(r'[0-9a-f]{64}', checksum) and file_digest(path) == checksum, 'Evidence artifact checksum mismatch')
        require(path.stat().st_mode & 0o077 == 0, 'Evidence must be private (0600)')
        return evidence

    def evidence(self, name):
        path = self.base / name
        require(path.is_file() and not path.is_symlink() and path.stat().st_mode & 0o077 == 0,
                f'Required private evidence missing: {path}')
        value = json.loads(path.read_text())
        require(value.get('sha') == self.sha and value.get('expected_current_sha') == self.expected,
                'Evidence is not bound to this release and baseline')
        return value

    def manual_acceptance_authorization(self):
        evidence = self.evidence('manual-acceptance.json')
        require(evidence.get('deployment_authorized') is True and
                evidence.get('paid_acceptance_by') == 'user' and
                evidence.get('automatic_paid_calls') is False,
                'Explicit user authorization to deploy with manual paid acceptance required')
        require(dt.timedelta(0) <= now() - timestamp(evidence['prepared_at']) <= dt.timedelta(hours=4),
                'Manual acceptance authorization is stale')
        self.artifact(evidence['authorization_evidence'])
        self.save('manual-acceptance-preflight.json', evidence)
        return evidence

    def identity(self):
        evidence = self.evidence('acceptance-identity.json')
        user_id = evidence.get('user_id')
        require(type(user_id) is int and user_id > 0, 'Explicit authorized acceptance user required')
        require(evidence.get('authorized') is True and evidence.get('dedicated_test_identity') is True,
                'Dedicated authorized acceptance identity required before switching')
        require(evidence.get('group_id') == 179 and evidence.get('model') == MODEL,
                'Acceptance must use the authorized group/model')
        require(evidence.get('login_verified') is True and evidence.get('concurrency') == 1 and
                Decimal(str(evidence.get('budget_usd', '0'))) > 0 and Decimal(str(evidence['budget_usd'])) <= 1,
                'Authenticated login, concurrency 1, and <= USD 1 budget required before deploy')
        require(dt.timedelta(0) <= now() - timestamp(evidence['prepared_at']) <= dt.timedelta(hours=4), 'Identity preparation is stale')
        self.artifact(evidence['authorization_evidence'])
        self.artifact(evidence['login_evidence'])
        require(evidence.get('group_access_verified') is True and evidence.get('model_catalog_verified') is True,
                'Verify authorized target-group access and model catalog before switching')
        self.artifact(evidence['availability_evidence'])
        users = self.rows(f"SELECT json_build_object('role',role,'status',status,'balance',balance,'concurrency',concurrency,'deleted',deleted_at IS NOT NULL)::text FROM users WHERE id={user_id}")
        require(len(users) == 1 and users[0]['role'] == 'user' and users[0]['status'] == 'active' and not users[0]['deleted'] and users[0]['concurrency'] == 1,
                'Acceptance identity must be an active ordinary user with concurrency 1')
        control = evidence.get('budget_control')
        require(control in ('dedicated_balance', 'bounded_runner'), 'Explicit acceptance budget control required')
        if control == 'dedicated_balance':
            # A dedicated pay-as-you-go balance bounds all automatically created Keys.
            require(0 < Decimal(str(users[0]['balance'])) <= Decimal(str(evidence['budget_usd'])), 'Dedicated account balance exceeds acceptance budget')
            require(self.sql(f"SELECT count(*) FROM user_subscriptions WHERE user_id={user_id} AND deleted_at IS NULL AND status='active' AND expires_at>now()") == '0',
                    'Subscription acceptance requires a prepared bounded runner')
        else:
            # Existing authorized balance/subscription identities require an inspected,
            # SHA256-pinned bounded acceptance runner prepared before switching.
            guard = evidence.get('budget_guard', {})
            limits = {'max_model_requests': 12, 'max_tool_requests': 4, 'max_input_bytes': 8192, 'max_output_tokens': 1024}
            require(all(type(guard.get(name)) is int and 0 < guard[name] <= limit for name, limit in limits.items()) and
                    guard.get('stop_on_unknown_billing') is True and guard.get('stop_at_budget') is True,
                    'Bounded runner must enforce all authorized request/token/expense limits')
            self.artifact(evidence['budget_guard_evidence'])
        self.save('identity-preflight.json', evidence)
        return evidence

    def git(self, *args):
        return self.run(['git', '-C', str(self.src), *args])

    def source_migrations(self, ref):
        names = self.git('ls-tree', '-r', '--name-only', ref, 'backend/migrations/').splitlines()
        return {Path(name).name: migration_checksum(self.run(['git', '-C', str(self.src), 'show', f'{ref}:{name}']).encode())
                for name in names if Path(name).parent.as_posix() == 'backend/migrations' and name.endswith('.sql')}

    def build(self):
        started = time.monotonic()
        require(not self.manifest_path.exists(), 'Release manifest already exists; use a new candidate SHA instead of overwriting evidence')
        current = self.inspect('sub2api')
        require(current['Config']['Labels'].get('org.opencontainers.image.revision') == self.expected,
                'Running production SHA differs from expected baseline')
        owner_path = self.base / 'source-owner.json'
        owner = {'sha': self.sha, 'expected_current_sha': self.expected, 'remote': REMOTE}
        if owner_path.exists():
            require(json.loads(owner_path.read_text()) == owner and not self.src.is_symlink(), 'Private source ownership mismatch')
        else:
            require(not self.src.exists() or not any(self.src.iterdir()), 'Unowned source directory is not empty')
            atomic_write(owner_path, json.dumps(owner))
        self.src.mkdir(mode=0o700, exist_ok=True)
        if not (self.src / '.git').exists():
            self.run(['git', 'init', str(self.src)])
            self.git('remote', 'add', 'origin', REMOTE)
        require(self.git('remote', 'get-url', 'origin') == REMOTE, 'Unexpected private source remote')
        require(self.git('status', '--porcelain') == '', 'Private release source has uncommitted changes')
        self.git('fetch', '--no-tags', 'origin', self.sha, self.expected)
        require(self.git('merge-base', '--is-ancestor', self.expected, self.sha) == '', 'Candidate does not include current production')
        self.git('checkout', '--detach', self.sha)
        require(self.git('rev-parse', 'HEAD') == self.sha, 'Candidate source mismatch')
        require(file_digest(Path(__file__)) == file_digest(self.src / 'deploy/chat_release.py'),
                'Run the release entrypoint from the fixed candidate SHA, not historical tooling')
        require(self.git('config', '-f', '.gitmodules', '--get', 'submodule.chat-demo.url') == 'https://github.com/dude1wudv/chat-demo.git', 'Unexpected fork origin')
        self.git('submodule', 'update', '--init', '--', 'chat-demo')
        link = self.git('ls-tree', 'HEAD', 'chat-demo').split()
        require(len(link) >= 3 and link[0] == '160000', 'chat-demo is not a gitlink')
        fork = self.run(['git', '-C', str(self.src / 'chat-demo'), 'rev-parse', 'HEAD'])
        require(fork == link[2], 'Fork checkout differs from gitlink')
        old = self.source_migrations(self.expected)
        allowed = migration_allowlist(old, self.source_migrations(self.sha))
        source_ready = time.monotonic()
        image = 'sub2api:hk-chat-' + self.sha[:12]
        self.run(['docker', 'build', '--progress=plain', '--build-arg', 'COMMIT=' + self.sha, '--build-arg', 'VERSION=' + self.sha,
                  '--label', 'org.opencontainers.image.revision=' + self.sha, '-t', image, str(self.src)])
        built = self.inspect(image)
        require(built['Config']['Labels'].get('org.opencontainers.image.revision') == self.sha, 'Built image revision mismatch')
        image_ready = time.monotonic()
        # Record every embedded asset hash; verify bytes, not just filenames/health.
        staging = self.audit / 'embedded'
        require(not staging.is_symlink(), 'Unsafe generated artifact directory')
        if staging.exists():
            shutil.rmtree(staging)
        staging.mkdir(mode=0o700)
        # Export the same asset stage copied into the Go image.
        self.run(['docker', 'build', '--progress=plain', '--target', 'frontend-assets',
                  '--output', 'type=local,dest=' + str(staging), str(self.src)])
        assets = {path.relative_to(staging).as_posix(): digest(path.read_bytes()) for path in staging.rglob('*') if path.is_file()}
        require(all(name in assets for name in ('index.html', 'chat-app/index.html', 'chat-app/LICENSE')) and
                any(name.startswith('chat-app/static/js/') for name in assets), 'Build is missing chat bundle/license')
        self.save('build-timing.json', {'sha': self.sha,
                  'source_and_migration_check_seconds': round(source_ready - started, 3),
                  'image_build_seconds': round(image_ready - source_ready, 3),
                  'asset_manifest_seconds': round(time.monotonic() - image_ready, 3)})
        self.manifest = {'version': 1, 'sha': self.sha, 'expected_current_sha': self.expected,
                         'fork_gitlink': fork, 'image': image, 'image_id': built['Id'],
                         'script_sha256': file_digest(Path(__file__)),
                         'old_image': current['Config']['Image'], 'old_image_id': current['Image'],
                         'migration_allowlist': allowed, 'assets': assets, 'built_at': now().isoformat(),
                         'backup_path': str(self.audit), 'phase': 'built'}
        self.persist()

    def compose(self, *args):
        return self.run(['docker', 'compose', '-f', str(COMPOSE), *args], cwd=str(COMPOSE.parent))

    def wait_healthy(self, revision):
        for _ in range(90):
            app = self.inspect('sub2api')
            require(app['Config']['Labels'].get('org.opencontainers.image.revision') == revision, 'Unexpected running revision')
            if app['State'].get('Health', {}).get('Status') == 'healthy':
                return app
            if app['State'].get('Status') in ('dead', 'exited'):
                break
            time.sleep(2)
        raise RuntimeError('Application did not become healthy')

    def backup(self, before):
        atomic_write(self.audit / 'compose.before.yml', COMPOSE.read_bytes())
        environment = COMPOSE.parent / '.env'
        if environment.is_file():
            atomic_write(self.audit / 'compose.env.before', environment.read_bytes())
        self.save('containers.before.json', before)
        self.save('migrations.before.json', self.migrations())
        self.manifest['retention_days'] = self.retention(before['sub2api'])
        cutoff = int(self.sql('SELECT coalesce(max(id),0) FROM usage_logs'))
        self.manifest['billing_cutoff_id'] = cutoff
        self.history(cutoff, 'history.before.json')
        dump = self.audit / 'db.before.dump'
        with dump.open('wb') as out, (self.audit / 'backup.stderr').open('wb') as error:
            subprocess.run(self.pg_command('pg_dump') + ['-Fc'], stdout=out, stderr=error, check=True)
        require(dump.stat().st_size > 0, 'Database backup empty')
        with dump.open('rb') as source, (self.audit / 'db.before.list').open('wb') as listing:
            subprocess.run(['docker', 'exec', '-i', 'sub2api-postgres', 'pg_restore', '--list'],
                           stdin=source, stdout=listing, stderr=subprocess.PIPE, check=True)
        require((self.audit / 'db.before.list').stat().st_size > 0, 'Database dump unreadable')
        app = before['sub2api']
        env = dict(item.split('=', 1) for item in app['Config']['Env'] if '=' in item)
        def host_path(container_path):
            require(container_path.startswith('/') and '..' not in container_path.split('/'), 'Persistent container paths must be absolute and normalized')
            matching = [item for item in app['Mounts'] if container_path == item['Destination'] or
                        container_path.startswith(item['Destination'].rstrip('/') + '/')]
            require(bool(matching), 'Cannot resolve configured private storage into a persistent mount')
            mount = max(matching, key=lambda value: len(value['Destination']))
            return Path(mount['Source']) / container_path[len(mount['Destination']):].lstrip('/')
        data_dir = env.get('DATA_DIR') or '/app/data'
        config = host_path(data_dir.rstrip('/') + '/config.yaml')
        configured = None
        if config.exists():
            atomic_write(self.audit / 'config.before.yaml', config.read_bytes())
            try:
                import yaml
            except ImportError as error:
                raise RuntimeError('Install the existing .github/release-tools/requirements-release.txt on HK before deploy') from error
            document = yaml.safe_load(config.read_text()) or {}
            require(isinstance(document, dict), 'Invalid application YAML configuration')
            chat_config = document.get('chat') or {}
            require(isinstance(chat_config, dict), 'Invalid chat YAML configuration')
            configured = chat_config.get('storage_dir')
        chat_dir = env.get('CHAT_STORAGE_DIR') or configured or data_dir.rstrip('/') + '/chat'
        require(isinstance(chat_dir, str) and chat_dir.rstrip('/') != data_dir.rstrip('/'), 'Chat backup must not target the general data directory')
        host_chat = host_path(chat_dir.rstrip('/'))
        require(not host_chat.is_symlink() and (not host_chat.exists() or host_chat.is_dir()), 'Unsafe private chat storage path')
        self.manifest['chat_storage_path'] = str(host_chat)
        if host_chat.exists():
            archive = self.audit / 'chat.before.tar'
            self.run(['tar', '-cpf', str(archive), '-C', str(host_chat.parent), host_chat.name])
            self.run(['tar', '-tf', str(archive)])
        checksums = {path.name: file_digest(path) for path in self.audit.iterdir()
                     if path.is_file() and path.name in ('db.before.dump', 'db.before.list', 'compose.before.yml',
                     'compose.env.before', 'config.before.yaml', 'chat.before.tar', 'containers.before.json', 'migrations.before.json', 'history.before.json')}
        self.manifest['backup_checksums'] = checksums
        self.persist()

    def guard_after(self):
        app = self.wait_healthy(self.sha)
        require(app['Image'] == self.manifest['image_id'], 'Running image ID differs from built artifact')
        require(not app['State'].get('OOMKilled') and app['RestartCount'] == 0, 'Candidate OOM/restart instability')
        before = json.loads((self.audit / 'containers.before.json').read_text())
        after = self.containers()
        verify_other_containers(before, after)
        verify_runtime_configuration(before['sub2api'], app, self.manifest['migration_allowlist'])
        require(self.retention(app) == self.manifest['retention_days'], 'Usage retention policy changed')
        migration_before = json.loads((self.audit / 'migrations.before.json').read_text())
        migrations = self.migrations()
        verify_migrations(migration_before, migrations, self.manifest['migration_allowlist'])
        self.guard_migration_indexes(self.manifest['migration_allowlist'])
        self.save('migrations.after.json', migrations)
        history = self.history(self.manifest['billing_cutoff_id'], 'history.after.json')
        result = verify_history(json.loads((self.audit / 'history.before.json').read_text()), history,
                                self.manifest['retention_days'], now(),
                                allow_newly_visible=self.allow_newly_visible_billing_rows)
        self.save('history.acceptance.json', result)
        self.save('containers.after.json', after)
        version = self.run(['docker', 'exec', 'sub2api', '/app/sub2api', '-version'])
        # The binary may report its version to stderr, retained in the command log.
        if self.sha not in version:
            version = self.run(['docker', 'exec', 'sub2api', 'sh', '-c', '/app/sub2api -version 2>&1'])
        require(self.sha in version, 'Binary version does not contain release SHA')
        return result

    def deploy(self, manual=False):
        started = time.monotonic()
        self.load()
        require(self.manifest['phase'] == 'built', 'Deploy requires a freshly built manifest')
        identity = None
        if manual:
            self.manual_acceptance_authorization()
        else:
            identity = self.identity()  # MUST complete before backups or switching.
        before = self.containers()
        app = before['sub2api']
        require(app['Config']['Labels'].get('org.opencontainers.image.revision') == self.expected and
                app['Image'] == self.manifest['old_image_id'], 'Production changed; do not replace parallel releases')
        version = self.run(['docker', 'exec', 'sub2api', 'sh', '-c', '/app/sub2api -version 2>&1'])
        require(self.expected in version, 'Running binary differs from expected current SHA')
        require(self.inspect(self.manifest['image'])['Id'] == self.manifest['image_id'], 'Candidate image tag changed')
        self.run(['caddy', 'validate', '--config', '/etc/caddy/Caddyfile'])
        backup_started = time.monotonic()
        self.backup(before)
        backup_ready = time.monotonic()
        old_migrations = json.loads((self.audit / 'migrations.before.json').read_text())
        baseline = set(self.source_migrations(self.expected))
        allowed = self.manifest['migration_allowlist']
        # Application rollback leaves schema additions in place. A repaired
        # candidate may reuse them only with the identical pinned checksum.
        require(baseline <= old_migrations.keys() and old_migrations.keys() - baseline <= allowed.keys(),
                'Database baseline has missing or unrelated migrations')
        require(all(old_migrations[name] == allowed[name] for name in old_migrations.keys() & allowed.keys()),
                'Previously applied chat migration differs from candidate')
        self.guard_migration_indexes(old_migrations.keys() & allowed.keys())
        self.manifest['preapplied_chat_migrations'] = sorted(old_migrations.keys() & allowed.keys())
        self.manifest['acceptance_mode'] = 'user_manual' if manual else 'automated'
        self.manifest['paid_acceptance'] = False
        if identity is not None:
            self.manifest['acceptance_user_id'] = identity['user_id']
        self.manifest['deploy_started_at'] = now().isoformat()
        self.manifest['phase'] = 'switching'
        self.persist()
        try:
            switch_started = time.monotonic()
            # Recheck immediately before mutation, not only before a potentially slow dump.
            require(self.inspect('sub2api')['Id'] == app['Id'], 'Application replaced during backup')
            require(COMPOSE.read_bytes() == (self.audit / 'compose.before.yml').read_bytes(), 'Compose changed during backup')
            if manual:
                self.manual_acceptance_authorization()
            else:
                self.identity()
            updated = replace_application_image(COMPOSE.read_text(), self.manifest['image'])
            self.manifest['candidate_compose_sha256'] = digest(updated.encode())
            self.persist()
            atomic_write(COMPOSE, updated)
            self.compose('config', '--quiet')
            self.compose('up', '-d', '--no-deps', 'sub2api')
            self.guard_after()
            health_started = time.monotonic()
            self.health_and_assets()
            self.save('deploy-timing.json', {'sha': self.sha,
                      'preflight_seconds': round(backup_started - started + switch_started - backup_ready, 3),
                      'backup_seconds': round(backup_ready - backup_started, 3),
                      'switch_and_invariants_seconds': round(health_started - switch_started, 3),
                      'health_and_assets_seconds': round(time.monotonic() - health_started, 3)})
            self.manifest['phase'] = ('deployed-awaiting-user-acceptance' if manual
                                      else 'deployed-awaiting-real-acceptance')
            self.persist()
        except Exception as error:
            self.save('rollback-trigger.json', {'phase': 'deploy', 'error': str(error), 'at': now().isoformat()})
            self.rollback()
            raise

    def fetch(self, url, *, resolve=None, expected=200, method='GET', origin=None):
        command = ['curl', '--silent', '--show-error', '--compressed',
                   '--connect-timeout', '8', '--max-time', '25',
                   '--retry', '2', '--retry-connrefused', '--retry-max-time', '30',
                   '--request', method]
        if method in ('GET', 'HEAD'):
            command.append('--retry-all-errors')
        if resolve:
            command += ['--resolve', resolve]
        if origin:
            command += ['--header', 'Origin: ' + origin]
        header = self.audit / 'http.headers'
        body = self.audit / 'http.body'
        status = self.run(command + ['-D', str(header), '-o', str(body), '-w', '%{http_code}', url])
        require(status == str(expected), 'HTTP status differs from expected for ' + url)
        return body.read_bytes(), header.read_text().lower()

    def health_endpoints(self):
        origin = 'http://127.0.0.1:8080'
        for url, resolve in [(origin + '/health', None)] + [(f'https://{domain}/health',
                f'{domain}:443:127.0.0.1' if local else None) for domain in DOMAINS for local in (True, False)]:
            body, _ = self.fetch(url, resolve=resolve)
            require(json.loads(body).get('status') == 'ok', 'Health response is not ok')

    def health_and_assets(self):
        self.health_endpoints()
        origin = 'http://127.0.0.1:8080'
        # Validate every byte of the exact frontend build, including lazy route chunks.
        # index.html on the main SPA has nonce/settings injection, so check assets exactly
        # and let authenticated browser evidence prove route/login behavior.
        for host in (origin,) + tuple('https://' + domain for domain in DOMAINS):
            for route in ('/chat', '/chat-models'):
                body, headers = self.fetch(host + route)
                require(b'<html' in body.lower() and 'x-frame-options: deny' in headers, 'Main route/header regression')
            _, headers = self.fetch(host + '/chat-app', expected=308)
            require('location: /chat-app/' in headers, 'Chat slash redirect missing')
            chat_index, _ = self.fetch(host + '/chat-app/')
            if digest(chat_index) != self.manifest['assets']['chat-app/index.html']:
                atomic_write(self.audit / 'chat-index-mismatch.html', chat_index)
                raise RuntimeError('Chat root did not serve this release bundle: ' + host)
            for name, checksum in self.manifest['assets'].items():
                if not (name.startswith('chat-app/') or name.startswith('assets/')):
                    continue
                url = host + '/' + urllib.parse.quote(name, safe='/')
                body, headers = self.fetch(url)
                require(digest(body) == checksum, 'Embedded asset differs from candidate: ' + name)
                # The CDN caches module requests with Origin separately from plain GETs.
                if host != origin and name.startswith('assets/') and name.endswith(('.js', '.mjs', '.css')):
                    module, _ = self.fetch(url, origin=host)
                    require(digest(module) == checksum, 'Browser asset differs from candidate: ' + name)
                if name.startswith('chat-app/'):
                    require('x-frame-options: sameorigin' in headers, 'Chat framing header missing')
                    csp = next((line for line in headers.splitlines() if line.startswith('content-security-policy:')), '')
                    require("frame-ancestors 'self'" in csp, 'Chat CSP must permit only same-origin ancestors')
            self.fetch(host + '/chat-app/static/missing-chat-release-proof.js', expected=404)
            self.fetch(host + '/api/v1/chat/presets', expected=401)
            # Exercise the real POST namespace with no credentials or paid calls.
            # An embedded SPA must never swallow the private scope guard.
            self.fetch(host + '/internal/chat/auxiliary/search', expected=404, method='POST')
            for route in ('/speech/asr', '/speech/tts', '/attachments/00000000-0000-0000-0000-000000000001/parse'):
                self.fetch(host + '/api/v1/chat' + route, expected=401, method='POST')
        self.save('health-static.json', {'sha': self.sha, 'checked_at': now().isoformat(),
                  'domains': DOMAINS, 'assets': len(self.manifest['assets']), 'paid_acceptance': False})

    def real_acceptance(self):
        evidence = self.evidence('real-acceptance.json')
        user_id = self.manifest['acceptance_user_id']
        require(evidence.get('user_id') == user_id and evidence.get('group_id') == 179 and evidence.get('model') == MODEL,
                'Real acceptance identity/group/model mismatch')
        require(evidence.get('real_paid_calls') is True and evidence.get('mock') is False,
                'Real paid evidence required; health/mock is not acceptance')
        require(timestamp(evidence['completed_at']) >= timestamp(self.manifest['deploy_started_at']) and
                timestamp(evidence['completed_at']) <= now(), 'Real acceptance evidence timestamp invalid')
        checks = evidence.get('checks', {})
        require(all(checks.get(name, {}).get('passed') is True for name in CHECKS), 'Mandatory authenticated browser scenario missing/failed')
        for name in CHECKS:
            self.artifact(checks[name]['evidence'])
        require(set(evidence.get('capabilities', {})) == {'image', 'document', 'search', 'read_url'}, 'Capability evidence incomplete')
        for capability, value in evidence['capabilities'].items():
            require(type(value.get('available')) is bool and value.get('result') == ('real_pass' if value['available'] else 'ui_disabled_backend_rejected'),
                    'Capability must be really tested or explicitly rejected: ' + capability)
            self.artifact(value['evidence'])
        request_ids = evidence.get('request_ids', [])
        tools = evidence.get('tool_request_ids', [])
        require(isinstance(request_ids, list) and 1 <= len(request_ids) <= 16 and len(set(request_ids)) == len(request_ids), 'Real request evidence invalid')
        require(isinstance(tools, list) and len(tools) <= 4 and set(tools) <= set(request_ids), 'Tool call budget exceeded')
        require(all(isinstance(value, str) and re.fullmatch(r'[A-Za-z0-9_.:-]{1,128}', value) for value in request_ids), 'Invalid request ID')
        rows = self.rows(f"SELECT json_build_object('id',u.id,'request_id',u.request_id,'group_id',u.group_id,'model',coalesce(u.requested_model,u.model),'billing_model',u.model,'actual_cost',u.actual_cost,'api_key_id',u.api_key_id,'key_user_id',k.user_id,'key_group_id',k.group_id)::text FROM usage_logs u LEFT JOIN api_keys k ON k.id=u.api_key_id WHERE u.user_id={user_id} AND u.id>{self.manifest['billing_cutoff_id']} ORDER BY u.id")
        require(len(rows) == len(request_ids) and {row['request_id'] for row in rows} == set(request_ids), 'DB usage does not match all real acceptance requests')
        require(all(row['group_id'] == 179 and (row['request_id'] in tools or row['model'] == MODEL) for row in rows), 'Unauthorized billing group/model')
        require(all(row['request_id'] not in tools or row['billing_model'] in ('deepseek-search', 'deepseek-fetch') for row in rows), 'Tool evidence does not refer to billed Search/Fetch calls')
        require(all(row['key_user_id'] == user_id and row['key_group_id'] == 179 for row in rows), 'Billed Key ownership/group mismatch')
        require(all(Decimal(str(row['actual_cost'])) >= 0 for row in rows), 'Negative charge cannot offset the acceptance budget')
        require(len(rows) - len(tools) <= 12, 'Model call budget exceeded')
        cost = sum((Decimal(str(row['actual_cost'])) for row in rows), Decimal(0))
        require(0 < cost <= 1 and cost == Decimal(str(evidence['actual_cost_usd'])), 'Actual paid cost missing, mismatched, or above USD 1')
        run_ids = evidence.get('run_ids', [])
        require(isinstance(run_ids, list) and len(run_ids) >= 4 and len(set(run_ids)) == len(run_ids) and
                all(re.fullmatch(r'[0-9a-fA-F-]{36}', value) for value in run_ids), 'Real cloud run evidence incomplete')
        runs = self.rows(f"SELECT json_build_object('id',id,'group_id',group_id,'model',model,'status',status,'gateway_request_ids',gateway_request_ids,'session_id',session_id)::text FROM chat_generation_runs WHERE user_id={user_id}")
        selected = [row for row in runs if str(row['id']) in run_ids]
        require(len(selected) == len(run_ids) and all(row['group_id'] == 179 and row['model'] == MODEL and row['status'] in ('done','stopped') for row in selected), 'Run ownership/status/model mismatch')
        linked = {value for row in selected for value in (row['gateway_request_ids'] or [])}
        require(set(request_ids) <= linked and any(row['status'] == 'stopped' for row in selected), 'Billing/run linkage or stopped partial run missing')
        require(sum(row['status'] == 'done' for row in selected) >= 3, 'Completed multi-turn/regeneration runs missing')
        marker = evidence.get('marker', '')
        require(isinstance(marker, str) and re.fullmatch(r'CHAT_OK_[A-Za-z0-9_-]{6,64}', marker), 'Random real-response marker missing')
        sessions = self.rows(f"SELECT json_build_object('id',id,'revision',revision,'has_marker',position('{marker}' in snapshot::text)>0)::text FROM chat_sessions WHERE user_id={user_id}")
        referenced = {str(row['session_id']) for row in selected}
        saved = [row for row in sessions if str(row['id']) in referenced]
        require(len(saved) == len(referenced) and all(row['revision'] > 0 for row in saved) and any(row['has_marker'] for row in saved),
                'Canonical server sessions/revisions/real response marker missing')
        require(self.sql(f"SELECT count(*) FROM chat_generation_runs WHERE user_id={user_id} AND status='running'") == '0', 'Acceptance left in-flight generation')
        # Test identity or every task Key must be disabled through normal product APIs.
        disabled = self.sql(f"SELECT count(*) FROM users WHERE id={user_id} AND (status<>'active' OR deleted_at IS NOT NULL)") == '1'
        active_keys = int(self.sql(f"SELECT count(*) FROM api_keys WHERE user_id={user_id} AND status='active' AND deleted_at IS NULL"))
        require(disabled or active_keys == 0, 'Acceptance identity/task Keys not disabled')
        self.save('real-acceptance-verified.json', {'sha': self.sha, 'user_id': user_id, 'request_count': len(rows),
                  'model_calls': len(rows) - len(tools), 'tool_calls': len(tools), 'actual_cost_usd': str(cost),
                  'run_ids': run_ids, 'verified_at': now().isoformat()})
        return {'request_count': len(rows), 'actual_cost_usd': str(cost)}

    def verify(self):
        self.load()
        require(self.manifest['phase'] == 'deployed-awaiting-real-acceptance', 'Verify requires deployed candidate')
        try:
            self.guard_after()
            self.health_and_assets()
            paid = self.real_acceptance()
            self.manifest.update(phase='verified', verified_at=now().isoformat(), paid_acceptance=paid)
            self.persist()
        except Exception as error:
            self.save('rollback-trigger.json', {'phase': 'verify', 'error': str(error), 'at': now().isoformat()})
            self.rollback()
            raise

    def rollback(self):
        if self.manifest is None:
            self.load()
        require('backup_checksums' in self.manifest, 'Rollback requires completed backups')
        current = self.inspect('sub2api')
        require(current['Image'] in (self.manifest['image_id'], self.manifest['old_image_id']),
                'Refusing to roll back an unrelated parallel release')
        allowed_compose = {self.manifest['backup_checksums']['compose.before.yml'],
                           self.manifest.get('candidate_compose_sha256'), self.manifest.get('rollback_compose_sha256')}
        require(digest(COMPOSE.read_bytes()) in allowed_compose, 'Compose changed outside this release; refusing overwrite')
        saved = self.audit / 'compose.before.yml'
        require(digest(saved.read_bytes()) == self.manifest['backup_checksums']['compose.before.yml'], 'Rollback Compose checksum mismatch')
        old = self.inspect(self.manifest['old_image_id'])
        require(old['Config']['Labels'].get('org.opencontainers.image.revision') == self.expected, 'Saved rollback image revision mismatch')
        # Pin immutable ID if an old tag was moved after deployment.
        text = replace_application_image(saved.read_text(), self.manifest['old_image_id'])
        self.manifest['rollback_compose_sha256'] = digest(text.encode())
        self.persist()
        allowed = self.manifest.get('migration_allowlist', {})
        guards = []
        if DOWNSTREAM_PORTAL_MIGRATION in allowed:
            guards.append(self.guard_downstream_rollback)
        if TEAMS_KEY_MIGRATION in allowed:
            guards.append(self.guard_teams_rollback)
        credential_migrations = CREDENTIAL_MIGRATIONS & allowed.keys()
        if credential_migrations:
            guards.append(lambda: self.guard_credential_rollback(credential_migrations))
        for guard in guards:
            guard()
        if guards and current['Image'] == self.manifest['image_id']:
            # Drain configuration writes before checking again and starting the old image.
            self.run(['docker', 'stop', current['Id']])
            try:
                for guard in guards:
                    guard()
            except Exception:
                if current['State'].get('Running') or current['State'].get('Restarting'):
                    self.run(['docker', 'start', current['Id']])
                raise
        atomic_write(COMPOSE, text)
        self.compose('config', '--quiet')
        self.compose('up', '-d', '--no-deps', 'sub2api')
        app = self.wait_healthy(self.expected)
        require(app['Image'] == self.manifest['old_image_id'], 'Rollback image ID mismatch')
        before = json.loads((self.audit / 'containers.before.json').read_text())
        verify_other_containers(before, self.containers())
        self.health_endpoints()
        # Database and chat files deliberately remain forward-only, including billed calls.
        self.manifest.update(phase='rolled-back', rolled_back_at=now().isoformat(), database_restored=False)
        self.persist()
        self.save('rollback.json', {'sha': self.sha, 'restored_image_id': self.manifest['old_image_id'],
                  'healthy': True, 'database_restored': False, 'chat_data_deleted': False})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--phase', choices=('build', 'deploy', 'verify', 'rollback'), required=True)
    parser.add_argument('--sha', required=True)
    parser.add_argument('--expected-current-sha', required=True)
    parser.add_argument('--manual-acceptance', action='store_true',
                        help='Deploy with explicit user-owned paid acceptance; requires pinned authorization evidence')
    args = parser.parse_args()
    require(not args.manual_acceptance or args.phase == 'deploy',
            '--manual-acceptance is only valid for deploy, never a paid verify shortcut')
    require(all(re.fullmatch(r'[0-9a-f]{40}', value) for value in (args.sha, args.expected_current_sha)), 'Fixed lowercase 40-hex SHAs required')
    require(args.sha != args.expected_current_sha, 'Release SHA must differ from production baseline')
    require(sys.platform == 'linux' and COMPOSE.is_file() and Path('/etc/caddy/Caddyfile').is_file(), 'Run only on the designated HK deployment host')
    import fcntl
    os.umask(0o077)
    RELEASES.mkdir(mode=0o700, parents=True, exist_ok=True)
    # Global lock prevents concurrent candidates from racing the same Compose/DB guards.
    with (RELEASES / '.chat-release.lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        release = Release(args.sha, args.expected_current_sha)
        try:
            if args.manual_acceptance:
                release.deploy(manual=True)
            else:
                getattr(release, args.phase)()
        except Exception as error:
            release.save('failure-' + str(time.time_ns()) + '.json', {'phase': args.phase, 'error': str(error), 'at': now().isoformat()})
            print('Chat release failed; inspect private HK evidence: ' + str(release.audit), file=sys.stderr)
            return 1
        print(json.dumps({'phase': args.phase, 'sha': args.sha, 'status': release.manifest['phase'],
                          'manifest': str(release.manifest_path)}))
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
