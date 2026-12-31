import datetime as dt
import importlib.util
import json
from pathlib import Path
import sqlite3
import tempfile
import unittest
from contextlib import closing
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('chat_release', Path(__file__).resolve().parents[1] / 'chat_release.py')
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)


class ChatReleaseTests(unittest.TestCase):
    def test_image_8k_upgrade_is_exact_and_can_resume_after_application_rollback(self):
        source = Path(__file__).resolve().parents[2] / 'backend/migrations'
        candidate = {p.name: release.migration_checksum(p.read_bytes()) for p in source.glob('*.sql')}
        before = dict(candidate)
        name = '254_allow_8k_image_usage.sql'
        for filename in release.HK_033_MIGRATIONS:
            before.pop(filename)
        allowed = release.migration_allowlist(before, candidate)
        self.assertEqual(allowed, release.HK_033_MIGRATIONS)
        for filename in allowed:
            with self.assertRaises(RuntimeError):
                release.migration_allowlist(before, {**before, filename: allowed[filename]})
        self.assertEqual(release.verify_migrations(before, candidate, allowed), allowed)
        self.assertEqual(release.verify_migrations(candidate, candidate, allowed), {})
        for invalid in ({**candidate, name: 'changed'}, {**candidate, '255_extra.sql': 'extra'},
                        {**candidate, next(iter(before)): 'changed'}):
            with self.assertRaises(RuntimeError):
                release.migration_allowlist(before, invalid)
        with self.assertRaises(RuntimeError):
            release.migration_allowlist({k:v for k,v in before.items() if k not in release.IMAGE_8K_MIGRATION}, candidate)
        candidate = before
        before = dict(candidate)
        name = '253_group_image_price_8k.sql'
        checksum = before.pop(name)
        allowed = release.migration_allowlist(before, candidate)
        self.assertEqual(allowed, {name: checksum})
        self.assertEqual(release.verify_migrations(before, candidate, allowed), allowed)
        self.assertEqual(release.verify_migrations(candidate, candidate, allowed), {})
        for invalid in ({**candidate, name: 'changed'}, {**candidate, '254_extra.sql': 'extra'},
                        {**candidate, next(iter(before)): 'changed'}):
            with self.assertRaises(RuntimeError):
                release.migration_allowlist(before, invalid)

    def test_runtime_guard_allows_only_support_ticket_enablement_with_migration(self):
        def container(*env, memory=1024):
            return {'Config': {'Env': ['BASE=value', *env]}, 'HostConfig': {'Memory': memory},
                    'Mounts': [], 'NetworkSettings': {'Networks': {}}}

        migrations = {release.SUPPORT_TICKET_MIGRATION: release.APPROVED_AUXILIARY_MIGRATIONS[release.SUPPORT_TICKET_MIGRATION]}
        flag = release.SUPPORT_TICKET_FLAG + 'true'
        for before in (container(), container(release.SUPPORT_TICKET_FLAG + 'false')):
            release.verify_runtime_configuration(before, container(flag), migrations)
        for before, after, allowed in (
            (container(), container(flag), {}),
            (container(flag), container(), migrations),
            (container(), container(flag, flag), migrations),
            (container(), container(flag, 'OTHER=value'), migrations),
            (container(), container(flag, memory=2048), migrations),
        ):
            with self.assertRaisesRegex(RuntimeError, 'Application runtime/resource configuration changed'):
                release.verify_runtime_configuration(before, after, allowed)

    def test_ollama_monitor_provider_migration_is_append_only(self):
        name = '390_ollama_cloud_channel_monitor_provider.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / name
        checksum = release.migration_checksum(source.read_bytes())
        before = {'389_usage_upstream_timing.sql': 'previous'}
        candidate = {**before, name: checksum}
        self.assertEqual(release.migration_allowlist(before, candidate), {name: checksum})
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**before, name: 'modified'})

    def test_credential_migration_allowlist_matches_sql_sources(self):
        source = Path(__file__).resolve().parents[2] / 'backend/migrations'
        candidate = {path.name: release.migration_checksum(path.read_bytes())
                     for path in source.glob('*.sql') if path.name[:3].isdigit() and 379 <= int(path.name[:3]) <= 384}
        self.assertEqual(len(candidate), 6)
        self.assertEqual(release.migration_allowlist({'378_previous.sql': 'old'},
                                                    {'378_previous.sql': 'old', **candidate}), candidate)
        self.assertIn(release.API_KEY_HASH_MIGRATION, candidate)

    def test_credential_rollback_checks_applied_migrations_only(self):
        worker = release.Release.__new__(release.Release)
        worker.migrations = lambda: {release.API_KEY_HASH_MIGRATION: 'applied'}
        with patch.object(worker, 'sql', return_value='t') as sql:
            worker.guard_credential_rollback({release.ATREST_MIGRATION})
            sql.assert_not_called()
            with self.assertRaisesRegex(RuntimeError, 'Hash-only API keys'):
                worker.guard_credential_rollback(release.CREDENTIAL_MIGRATIONS)
            self.assertIn('key_hash IS NOT NULL', sql.call_args.args[0])

    def test_chat_migrations_are_append_only_and_exact(self):
        old = {'001_initial.sql': 'a', '002_previous.sql': 'b'}
        candidate = {**old, '003_user_chat.sql': 'c'}
        allowed = release.migration_allowlist(old, candidate)
        self.assertEqual(allowed, {'003_user_chat.sql': 'c'})
        self.assertEqual(release.verify_migrations(old, candidate, allowed), allowed)
        for invalid in ({**candidate, '004_other.sql': 'd'}, {**candidate, '001_initial.sql': 'changed'},
                        {**old, '002_user_chat.sql': 'c'}, old):
            with self.assertRaises(RuntimeError):
                release.migration_allowlist(old, invalid)
        with self.assertRaises(RuntimeError):
            release.verify_migrations(old, {**candidate, '004_other.sql': 'd'}, allowed)
        with self.assertRaises(RuntimeError):
            release.verify_migrations(old, {**candidate, '002_previous.sql': 'changed'}, allowed)

    def test_chat_update_without_new_migrations_preserves_exact_schema(self):
        before = {'001_initial.sql': 'a', '002_user_chat.sql': 'b'}
        allowed = release.migration_allowlist(before, dict(before))
        self.assertEqual(allowed, {})
        self.assertEqual(release.verify_migrations(before, before, allowed), {})
        for candidate in ({'001_initial.sql': 'a'}, {**before, '002_user_chat.sql': 'changed'}):
            with self.assertRaises(RuntimeError):
                release.migration_allowlist(before, candidate)
        with self.assertRaises(RuntimeError):
            release.verify_migrations(before, {**before, '003_unexpected.sql': 'c'}, allowed)

    def test_auxiliary_migration_requires_exact_source_checksum(self):
        source = Path(__file__).resolve().parents[2] / 'backend/migrations/344_chat_auxiliary.sql'
        checksum = release.migration_checksum(source.read_bytes())
        before = {'342_user_chat.sql': 'chat', '343_previous.sql': 'previous'}
        candidate = {**before, '344_chat_auxiliary.sql': checksum}
        self.assertEqual(release.migration_allowlist(before, candidate), {'344_chat_auxiliary.sql': checksum})
        for name, value in [('344_chat_auxiliary.sql', 'modified'), ('344_unapproved.sql', checksum), ('345_chat_auxiliary.sql', checksum)]:
            with self.assertRaises(RuntimeError):
                release.migration_allowlist(before, {**before, name: value})

    def test_gpt62_migration_is_allowed_for_webhook_release(self):
        migration = '350_external_quality_gpt62_models.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / migration
        before = {'349_group_usage_rollup_retention_nonblocking.sql': 'previous'}
        added = {migration: release.migration_checksum(source.read_bytes())}
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)

    def test_gpt_quality_group_bindings_migration_is_allowed_for_webhook_release(self):
        migration = '386_external_quality_gpt_groups.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / migration
        before = {release.SUPPORT_TICKET_MIGRATION: release.APPROVED_AUXILIARY_MIGRATIONS[release.SUPPORT_TICKET_MIGRATION]}
        added = {migration: release.migration_checksum(source.read_bytes())}
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)

    def test_gpt63_quality_migration_requires_exact_checksum(self):
        migration = '387_external_quality_gpt63_astra.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / migration
        before = {'386_external_quality_gpt_groups.sql': 'previous'}
        added = {migration: release.migration_checksum(source.read_bytes())}
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**before, migration: 'modified'})

    def test_quality_signals_migration_requires_exact_checksum(self):
        migration = '392_external_quality_signals.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / migration
        before = {'391_scheduled_probe_options.sql': 'previous'}
        added = {migration: release.migration_checksum(source.read_bytes())}
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**before, migration: 'modified'})

    def test_zero_output_evidence_requires_exact_checksum(self):
        migration = '388_usage_zero_output_evidence.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / migration
        before = {'387_external_quality_gpt63_astra.sql': 'previous'}
        added = {migration: release.migration_checksum(source.read_bytes())}
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**before, migration: 'modified'})

    def test_usage_upstream_timing_requires_exact_checksum(self):
        migration = '389_usage_upstream_timing.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / migration
        before = {'388_usage_zero_output_evidence.sql': 'previous'}
        added = {migration: release.migration_checksum(source.read_bytes())}
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**before, migration: 'modified'})

    def test_grok_fee_migration_is_allowed_for_webhook_release(self):
        migration = '354_group_grok_moderation_refusal_price.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / migration
        before = {'353_group_daily_reset_mode.sql': 'previous'}
        added = {migration: release.migration_checksum(source.read_bytes())}
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**before, migration: 'modified'})

    def test_downstream_portal_migrations_are_allowed_for_webhook_release(self):
        migrations = (
            '355_api_key_downstream_portal.sql',
            '356_add_ops_error_logs_api_key_time_index_notx.sql',
        )
        before = {'354_group_grok_moderation_refusal_price.sql': 'previous'}
        added = {
            name: release.migration_checksum((Path(__file__).resolve().parents[2] / 'backend/migrations' / name).read_bytes())
            for name in migrations
        }
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**before, **added, migrations[0]: 'modified'})

    def test_charity_responses_migration_is_allowed_for_webhook_release(self):
        migration = '357_charity_group_responses_only.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / migration
        before = {'356_add_ops_error_logs_api_key_time_index_notx.sql': 'previous'}
        added = {migration: release.migration_checksum(source.read_bytes())}
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**before, migration: 'modified'})

    def test_charity_accounts_migration_is_allowed_for_webhook_release(self):
        migration = '358_charity_github_accounts.sql'
        source = Path(__file__).resolve().parents[2] / 'backend/migrations' / migration
        before = {'357_charity_group_responses_only.sql': 'previous'}
        added = {migration: release.migration_checksum(source.read_bytes())}
        self.assertEqual(release.migration_allowlist(before, {**before, **added}), added)
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**before, migration: 'modified'})

    def test_chat_retry_reuses_preapplied_chat_checksums_without_db_rollback(self):
        source_old = {'001_initial.sql': 'a'}
        previous_failed = {**source_old, '002_user_chat.sql': 'b'}
        candidate = {**previous_failed, '003_user_chat.sql': 'c'}
        allowed = release.migration_allowlist(source_old, candidate)
        self.assertEqual(release.verify_migrations(previous_failed, candidate, allowed), {'003_user_chat.sql': 'c'})
        self.assertEqual(release.verify_migrations(candidate, candidate, allowed), {})
        with self.assertRaises(RuntimeError):
            release.verify_migrations({**previous_failed, '002_user_chat.sql': 'wrong'}, candidate, allowed)

    def test_chat_migration_allowlist_preserves_legacy_letter_suffixes(self):
        before = {'006b_guard_users_allowed_groups.sql': 'legacy', '341_previous.sql': 'current'}
        candidate = {**before, '342_user_chat.sql': 'chat'}
        self.assertEqual(release.migration_allowlist(before, candidate), {'342_user_chat.sql': 'chat'})
        with self.assertRaises(RuntimeError):
            release.migration_allowlist(before, {**candidate, '006b_guard_users_allowed_groups.sql': 'changed'})
        with self.assertRaises(RuntimeError):
            release.migration_allowlist({'unversioned.sql': 'old'}, {'unversioned.sql': 'old', '342_user_chat.sql': 'chat'})

    def test_chat_source_migrations_match_flat_sql_loader(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            names = ['006b_guard_users_allowed_groups.sql', '108a_auth_report.sql', '341_previous.sql']
            worker.git = lambda *args: '\n'.join(['backend/migrations/' + name for name in names] +
                                                ['backend/migrations/test/999_fixture.sql', 'backend/migrations/embed.go'])
            worker.run = lambda args: '\nSELECT 1;\n'
            self.assertEqual(worker.source_migrations(worker.expected),
                             {name: release.digest(b'SELECT 1;') for name in names})

    def test_chat_migration_checksum_matches_trimmed_lf_build(self):
        self.assertEqual(release.migration_checksum(b' \r\nSELECT 1;\r\n '), release.digest(b'SELECT 1;'))

    def test_chat_compose_edits_only_application_image(self):
        original = ('name: deployment\nservices:\n  sub2api:\n    image: old:tag # preserve\n'
                    '    environment:\n      IMAGE: old:tag\n  postgres:\n    image: old:tag\n'
                    'volumes:\n  data:\n')
        actual = release.replace_application_image(original, 'sub2api:hk-chat-abcdef')
        self.assertEqual(actual, original.replace('image: old:tag # preserve', 'image: sub2api:hk-chat-abcdef # preserve'))
        with self.assertRaises(RuntimeError):
            release.replace_application_image('services:\n  postgres:\n    image: postgres:18\n', 'new')
        with self.assertRaises(RuntimeError):
            release.replace_application_image('services:\n  sub2api:\n    image: a\n    image: b\n', 'new')

    def test_chat_history_allows_only_expired_removal(self):
        at = dt.datetime(2026, 11, 13, tzinfo=dt.timezone.utc)
        before = {'1': {'created_at': '2026-01-01T00:00:00+00:00', 'sha256': 'old'},
                  '2': {'created_at': '2026-11-12T00:00:00+00:00', 'sha256': 'new'}}
        result = release.verify_history(before, {'2': before['2']}, 30, at)
        self.assertEqual(result['expired_rows_removed'], 1)
        with self.assertRaises(RuntimeError):
            release.verify_history(before, {}, 30, at)
        with self.assertRaises(RuntimeError):
            release.verify_history(before, {'2': before['2']}, 0, at)
        with self.assertRaises(RuntimeError):
            release.verify_history(before, {**before, '2': {**before['2'], 'sha256': 'changed'}}, 30, at)

    def test_history_fingerprint_allows_only_new_null_snapshot_columns(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            worker.pg_command = lambda command: [command]

            def fingerprint(row):
                with patch.object(release.subprocess, 'Popen') as popen:
                    raw = row if isinstance(row, str) else json.dumps(row)
                    popen.return_value.stdout = iter([(raw + '\n').encode()])
                    popen.return_value.wait.return_value = 0
                    return worker.history(1, 'history.json')['1']

            row = {'id': 1, 'created_at': '2026-11-14T00:00:00+00:00', 'actual_cost': 0.5, 'old_nullable': None}
            baseline = fingerprint(row)
            null_snapshots = {'chat_auxiliary_usage': None, 'downstream_rate_multiplier': None,
                              'downstream_cost': None, 'team_id': None, 'zero_output_evidence': None,
                              'upstream_first_byte_ms': None, 'downstream_write_ms': None}
            self.assertEqual(baseline, fingerprint({**row, **null_snapshots}))
            for changed in ({**row, 'actual_cost': 0.6},
                            {**row, 'chat_auxiliary_usage': {'kind': 'tts'}},
                            {**row, 'downstream_rate_multiplier': 1.25},
                            {**row, 'downstream_cost': 0},
                            {**row, 'team_id': 1},
                            {**row, 'zero_output_evidence': {'source': 'stream'}},
                            {**row, 'upstream_first_byte_ms': 0},
                            {**row, 'downstream_write_ms': 1234},
                            {**row, 'unexpected_column': None},
                            {key: value for key, value in row.items() if key != 'old_nullable'}):
                self.assertNotEqual(baseline, fingerprint(changed))
            precise = '{"id":1,"created_at":"2026-11-14T00:00:00+00:00","actual_cost":999999999.00000001}'
            self.assertNotEqual(fingerprint(precise), fingerprint(precise.replace('.00000001', '.00000002')))

    def test_release_rejects_bad_browser_cache_even_when_plain_asset_matches(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            asset = 'assets/console-TeamsView-AbCd1234.js'
            worker.manifest = {'assets': {'chat-app/index.html': release.digest(b'chat'),
                                          asset: release.digest(b'module')}}
            host = 'https://' + release.DOMAINS[0]

            def fake_run(args):
                url = args[-1]
                body = b'<html>'
                status = '200'
                if url.endswith('/chat-app'):
                    status = '308'
                elif '/chat-app/' in url:
                    body = b'chat'
                elif url.endswith(asset):
                    body = b'module'
                    if '--header' in args:
                        self.assertEqual(args[args.index('--header') + 1], 'Origin: ' + host)
                        self.assertEqual(url, host + '/' + asset)
                        status = '502'
                elif '/api/' in url:
                    status = '401'
                elif '/internal/' in url:
                    status = '404'
                if url.endswith('missing-chat-release-proof.js'):
                    status = '404'
                (worker.audit / 'http.headers').write_text(
                    'Location: /chat-app/\nX-Frame-Options: DENY\nX-Frame-Options: SAMEORIGIN\n'
                    "Content-Security-Policy: frame-ancestors 'self'\n")
                (worker.audit / 'http.body').write_bytes(body)
                return status

            worker.run = fake_run
            with patch.object(worker, 'health_endpoints'), self.assertRaisesRegex(RuntimeError, 'HTTP status.*TeamsView'):
                worker.health_and_assets()

    def test_chat_anonymous_auxiliary_probe_uses_post(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            commands = []

            def fake_run(args):
                commands.append(args)
                (worker.audit / 'http.headers').write_text('HTTP/1.1 404 Not Found\n')
                (worker.audit / 'http.body').write_bytes(b'')
                return '404'

            worker.run = fake_run
            worker.fetch('http://127.0.0.1:8080/internal/chat/auxiliary/search', expected=404, method='POST')
            self.assertEqual(commands[0][commands[0].index('--request') + 1], 'POST')
            self.assertNotIn('Authorization', ' '.join(commands[0]))

    def test_chat_unrelated_container_restart_is_fatal(self):
        before = {'postgres': {'Id': 'db', 'State': {'StartedAt': 'then'}, 'RestartCount': 0}}
        release.verify_other_containers(before, before)
        with self.assertRaises(RuntimeError):
            release.verify_other_containers(before, {'postgres': {**before['postgres'], 'RestartCount': 1}})

    def test_chat_evidence_required_before_any_switch(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            worker.load = lambda: None
            worker.manifest = {'phase': 'built'}
            called = []
            worker.containers = lambda: called.append('containers')
            worker.compose = lambda *args: called.append('compose')
            for manual in (False, True):
                with self.assertRaises(RuntimeError):
                    worker.deploy(manual=manual)
            self.assertEqual(called, [])

    def test_chat_manual_acceptance_requires_explicit_fresh_authorization(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            proof = {'deployment_authorized': True, 'paid_acceptance_by': 'user',
                     'automatic_paid_calls': False, 'prepared_at': release.now().isoformat(),
                     'authorization_evidence': {'path': 'authorization.txt', 'sha256': 'c' * 64}}
            worker.evidence = lambda name: proof
            artifacts = []
            worker.artifact = lambda value: artifacts.append(value)
            self.assertEqual(worker.manual_acceptance_authorization(), proof)
            self.assertEqual(artifacts, [proof['authorization_evidence']])
            for field, value in (('deployment_authorized', False), ('paid_acceptance_by', 'agent'),
                                 ('automatic_paid_calls', True),
                                 ('prepared_at', (release.now() - dt.timedelta(hours=5)).isoformat())):
                previous = proof[field]
                proof[field] = value
                with self.subTest(field=field), self.assertRaises(RuntimeError):
                    worker.manual_acceptance_authorization()
                proof[field] = previous

    def test_chat_manual_deploy_keeps_guards_without_identity_or_paid_calls(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)), \
                patch.object(release, 'COMPOSE', Path(directory) / 'compose.yml'):
            worker = release.Release('a' * 40, 'b' * 40)
            original = 'services:\n  sub2api:\n    image: old:tag\n'
            release.COMPOSE.write_text(original)
            worker.load = lambda: None
            worker.manifest = {'phase': 'built', 'old_image_id': 'old-image', 'image': 'new:tag',
                               'image_id': 'new-image', 'migration_allowlist': {'002_user_chat.sql': 'chat'}}
            app = {'Id': 'old-container', 'Image': 'old-image',
                   'Config': {'Labels': {'org.opencontainers.image.revision': worker.expected}}}
            worker.inspect = lambda name: app if name == 'sub2api' else {'Id': 'new-image'}
            worker.containers = lambda: {'sub2api': app}
            worker.run = lambda args, **kwargs: worker.expected if args[0] == 'docker' else ''
            worker.source_migrations = lambda ref: {'001_initial.sql': 'old'}
            worker.evidence = lambda name: {'deployment_authorized': True, 'paid_acceptance_by': 'user',
                    'automatic_paid_calls': False, 'prepared_at': release.now().isoformat(),
                    'authorization_evidence': {}}
            worker.artifact = lambda value: value
            worker.identity = lambda: self.fail('manual deployment must not acquire a paid-test identity')
            worker.sql = lambda statement: self.fail('manual deployment must not mutate account/billing data')
            worker.real_acceptance = lambda: self.fail('manual deployment must not claim paid acceptance')
            calls = []
            def backup(before):
                calls.append('backup')
                release.atomic_write(worker.audit / 'compose.before.yml', release.COMPOSE.read_bytes())
                worker.save('migrations.before.json', {'001_initial.sql': 'old'})
            worker.backup = backup
            worker.compose = lambda *args: calls.append(args[0])
            worker.guard_after = lambda: calls.append('guard')
            worker.health_and_assets = lambda: calls.append('health')
            worker.rollback = lambda: self.fail('successful manual deploy must not roll back')
            worker.deploy(manual=True)
            self.assertEqual(calls, ['backup', 'config', 'up', 'guard', 'health'])
            self.assertEqual(worker.manifest['phase'], 'deployed-awaiting-user-acceptance')
            self.assertEqual(worker.manifest['acceptance_mode'], 'user_manual')
            self.assertFalse(worker.manifest['paid_acceptance'])
            self.assertNotIn('acceptance_user_id', worker.manifest)
            self.assertIn('image: new:tag', release.COMPOSE.read_text())

    def test_chat_manual_handoff_is_not_an_automated_verification_shortcut(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            worker.load = lambda: None
            worker.manifest = {'phase': 'deployed-awaiting-user-acceptance'}
            worker.rollback = lambda: self.fail('manual handoff must not trigger an automatic rollback')
            with self.assertRaises(RuntimeError):
                worker.verify()
            self.assertEqual(worker.manifest['phase'], 'deployed-awaiting-user-acceptance')
        with patch.object(release.sys, 'argv', ['chat_release.py', '--phase', 'verify', '--sha', 'a' * 40,
                                             '--expected-current-sha', 'b' * 40, '--manual-acceptance']):
            with self.assertRaisesRegex(RuntimeError, 'only valid for deploy'):
                release.main()

    def test_chat_existing_subscription_identity_requires_bounded_prepared_runner(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            proof = {'user_id': 12, 'authorized': True, 'dedicated_test_identity': True,
                     'group_id': 179, 'model': release.MODEL, 'login_verified': True,
                     'group_access_verified': True, 'model_catalog_verified': True,
                     'concurrency': 1, 'budget_usd': '1', 'prepared_at': release.now().isoformat(),
                     'authorization_evidence': {}, 'login_evidence': {}, 'availability_evidence': {},
                     'budget_control': 'bounded_runner', 'budget_guard_evidence': {},
                     'budget_guard': {'max_model_requests': 12, 'max_tool_requests': 4,
                                      'max_input_bytes': 8192, 'max_output_tokens': 1024,
                                      'stop_on_unknown_billing': True, 'stop_at_budget': True}}
            worker.evidence = lambda name: proof
            worker.artifact = lambda value: value
            worker.rows = lambda statement: [{'role': 'user', 'status': 'active', 'balance': 5,
                                               'concurrency': 1, 'deleted': False}]
            worker.sql = lambda statement: self.fail('bounded runner must not forbid authorized subscription accounts')
            self.assertEqual(worker.identity()['user_id'], 12)
            proof['budget_guard']['max_model_requests'] = 13
            with self.assertRaises(RuntimeError):
                worker.identity()

    def test_chat_missing_real_paid_evidence_rolls_back_not_passes(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            worker.load = lambda: None
            worker.manifest = {'phase': 'deployed-awaiting-real-acceptance'}
            calls = []
            worker.guard_after = lambda: calls.append('guard')
            worker.health_and_assets = lambda: calls.append('health')
            worker.rollback = lambda: calls.append('rollback')
            with self.assertRaises(RuntimeError):
                worker.verify()
            self.assertEqual(calls, ['guard', 'health', 'rollback'])

    def test_chat_health_or_mock_cannot_claim_real_acceptance(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            worker.manifest = {'acceptance_user_id': 12}
            worker.evidence = lambda name: {'user_id': 12, 'group_id': 179, 'model': release.MODEL,
                                            'real_paid_calls': False, 'mock': True}
            with self.assertRaises(RuntimeError):
                worker.real_acceptance()

    def test_chat_real_evidence_requires_matching_owned_billing_and_cloud_runs(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)):
            worker = release.Release('a' * 40, 'b' * 40)
            worker.manifest = {'acceptance_user_id': 12, 'billing_cutoff_id': 10,
                               'deploy_started_at': (release.now() - dt.timedelta(minutes=5)).isoformat()}
            run_ids = ['00000000-0000-4000-8000-' + str(index).zfill(12) for index in range(4)]
            ids = ['chat-request-' + str(index) for index in range(4)]
            evidence = {'user_id': 12, 'group_id': 179, 'model': release.MODEL,
                        'real_paid_calls': True, 'mock': False, 'completed_at': release.now().isoformat(),
                        'checks': {name: {'passed': True, 'evidence': {}} for name in release.CHECKS},
                        'capabilities': {name: {'available': False, 'result': 'ui_disabled_backend_rejected', 'evidence': {}}
                                         for name in ('image', 'document', 'search', 'read_url')},
                        'request_ids': ids, 'tool_request_ids': [], 'actual_cost_usd': '0.04',
                        'run_ids': run_ids, 'marker': 'CHAT_OK_abcdef'}
            worker.evidence = lambda name: evidence
            worker.artifact = lambda value: value
            bills = [{'id': index + 11, 'request_id': request, 'group_id': 179, 'model': release.MODEL,
                      'actual_cost': '0.01', 'api_key_id': 20, 'key_user_id': 12, 'key_group_id': 179}
                     for index, request in enumerate(ids)]
            runs = [{'id': run_id, 'group_id': 179, 'model': release.MODEL,
                     'status': 'done' if index < 3 else 'stopped',
                     'gateway_request_ids': [ids[index]], 'session_id': 'cloud-session'}
                    for index, run_id in enumerate(run_ids)]
            def rows(statement):
                if 'FROM usage_logs' in statement:
                    return bills
                if 'FROM chat_generation_runs' in statement:
                    return runs
                return [{'id': 'cloud-session', 'revision': 2, 'has_marker': True}]
            worker.rows = rows
            worker.sql = lambda statement: '1' if 'FROM users' in statement else '0'
            self.assertEqual(worker.real_acceptance(), {'request_count': 4, 'actual_cost_usd': '0.04'})
            bills[0]['key_user_id'] = 99
            with self.assertRaises(RuntimeError):
                worker.real_acceptance()

    def test_chat_rollback_never_changes_database_or_other_services(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)), \
                patch.object(release, 'COMPOSE', Path(directory) / 'compose.yml'):
            worker = release.Release('a' * 40, 'b' * 40)
            original = 'services:\n  sub2api:\n    image: old:tag\n  postgres:\n    image: postgres:18\n'
            candidate = release.replace_application_image(original, 'new:tag')
            release.atomic_write(worker.audit / 'compose.before.yml', original)
            release.atomic_write(release.COMPOSE, candidate)
            old = {'Image': 'sha256:old', 'Config': {'Labels': {'org.opencontainers.image.revision': 'b' * 40}}}
            worker.manifest = {'image_id': 'sha256:new', 'old_image_id': 'sha256:old',
                               'backup_checksums': {'compose.before.yml': release.digest(original.encode())},
                               'candidate_compose_sha256': release.digest(candidate.encode())}
            worker.inspect = lambda name: old
            worker.wait_healthy = lambda revision: old
            worker.containers = lambda: {}
            (worker.audit / 'containers.before.json').write_text('{}')
            worker.fetch = lambda *args, **kwargs: (b'{"status":"ok"}', '')
            commands = []
            worker.compose = lambda *args: commands.append(args)
            worker.sql = lambda statement: self.fail('rollback must not mutate/restore DB')
            worker.rollback()
            self.assertEqual(commands, [('config', '--quiet'), ('up', '-d', '--no-deps', 'sub2api')])
            self.assertIn('image: sha256:old', release.COMPOSE.read_text())
            self.assertIn('image: postgres:18', release.COMPOSE.read_text())
            self.assertFalse(worker.manifest['database_restored'])

    def test_chat_rollback_refuses_parallel_compose_edit(self):
        with tempfile.TemporaryDirectory() as directory, patch.object(release, 'RELEASES', Path(directory)), \
                patch.object(release, 'COMPOSE', Path(directory) / 'compose.yml'):
            worker = release.Release('a' * 40, 'b' * 40)
            release.COMPOSE.write_text('parallel change')
            worker.manifest = {'image_id': 'new', 'old_image_id': 'old',
                               'backup_checksums': {'compose.before.yml': 'old-checksum'}}
            worker.inspect = lambda name: {'Image': 'new'}
            with self.assertRaises(RuntimeError):
                worker.rollback()
            self.assertEqual(release.COMPOSE.read_text(), 'parallel change')

    def test_rollback_to_pre_downstream_image_checks_enabled_and_previously_shared_keys(self):
        ordinary = (False, None, None)
        enabled = (True, None, None)
        shared_but_disabled = (False, 'shared-slug', None)
        cases = (
            ('unconfigured first rollout', 'new', ordinary, ordinary, ['check', 'stop', 'check', 'config', 'up']),
            ('enabled without a slug', 'new', enabled, enabled, ['check']),
            ('disabled with a slug', 'new', shared_but_disabled, shared_but_disabled, ['check']),
            ('slug written during stop', 'new', ordinary, shared_but_disabled, ['check', 'stop', 'check', 'start']),
            ('pre-portal container already present', 'old', shared_but_disabled, shared_but_disabled, ['check']),
        )
        for case, current_image, before_stop, after_stop, expected in cases:
            with self.subTest(case=case), tempfile.TemporaryDirectory() as directory, \
                    closing(sqlite3.connect(':memory:')) as db, \
                    patch.object(release, 'RELEASES', Path(directory)), \
                    patch.object(release, 'COMPOSE', Path(directory) / 'compose.yml'):
                worker = release.Release('a' * 40, 'b' * 40)
                original = 'services:\n  sub2api:\n    image: old:tag\n'
                candidate = release.replace_application_image(original, 'new:tag')
                release.atomic_write(worker.audit / 'compose.before.yml', original)
                release.atomic_write(release.COMPOSE, candidate)
                worker.manifest = {
                    'image_id': 'sha256:new', 'old_image_id': 'sha256:old',
                    'migration_allowlist': {release.DOWNSTREAM_PORTAL_MIGRATION: 'portal-checksum'},
                    'backup_checksums': {'compose.before.yml': release.digest(original.encode())},
                    'candidate_compose_sha256': release.digest(candidate.encode()),
                }
                old = {'Image': 'sha256:old', 'Config': {'Labels': {'org.opencontainers.image.revision': worker.expected}}}
                current = {'Image': 'sha256:' + current_image, 'Id': 'candidate', 'State': {'Running': current_image == 'new'}}
                worker.inspect = lambda name: current if name == 'sub2api' else old
                worker.migrations = lambda: worker.manifest['migration_allowlist']
                db.execute('CREATE TABLE api_keys (downstream_enabled BOOL, downstream_slug TEXT, deleted_at TEXT)')
                db.execute('INSERT INTO api_keys VALUES (?, ?, ?)', before_stop)
                calls = []

                def query(statement):
                    calls.append('check')
                    return 't' if db.execute(statement).fetchone()[0] else 'f'

                def run(args):
                    command = args[1]
                    self.assertEqual(args, ['docker', command, 'candidate'])
                    calls.append(command)
                    if command == 'stop':
                        db.execute('UPDATE api_keys SET downstream_enabled = ?, downstream_slug = ?, deleted_at = ?', after_stop)

                worker.sql = query
                worker.run = run
                worker.compose = lambda *args: calls.append(args[0])
                worker.wait_healthy = lambda revision: old
                worker.containers = lambda: {}
                worker.health_endpoints = lambda: None
                worker.save('containers.before.json', {})
                if 'up' in expected:
                    worker.rollback()
                    self.assertIn('image: sha256:old', release.COMPOSE.read_text())
                    self.assertEqual(worker.manifest['phase'], 'rolled-back')
                else:
                    with self.assertRaisesRegex(RuntimeError, 'Enabled or previously shared downstream API keys'):
                        worker.rollback()
                    self.assertEqual(release.COMPOSE.read_text(), candidate)
                self.assertEqual(calls, expected)


if __name__ == '__main__':
    unittest.main()
