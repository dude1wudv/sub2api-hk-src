import contextlib
import importlib.util
import io
import json
import tempfile
import unittest
import urllib.error
from pathlib import Path
from unittest import mock


SCRIPT = Path(__file__).with_name('sync.py')
SPEC = importlib.util.spec_from_file_location('external_quality_sync', SCRIPT)
sync = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(sync)


class SyncTests(unittest.TestCase):
    def setUp(self):
        original_root = sync.ROOT
        self.addCleanup(setattr, sync, 'ROOT', original_root)

    def test_admin_key_prefers_server_file_without_reading_database(self):
        with tempfile.TemporaryDirectory() as directory:
            sync.ROOT = Path(directory)
            (sync.ROOT / 'admin.key').write_text('adm_sc_server-only-secret\n')
            with mock.patch.object(sync.subprocess, 'check_output') as query:
                self.assertEqual(sync.admin_key(), 'adm_sc_server-only-secret')
            query.assert_not_called()

    def test_admin_key_empty_server_file_does_not_fall_back(self):
        with tempfile.TemporaryDirectory() as directory:
            sync.ROOT = Path(directory)
            (sync.ROOT / 'admin.key').write_text(' \n')
            with mock.patch.object(sync.subprocess, 'check_output') as query:
                with self.assertRaises(sync.AdminIntegrationKeyMissing):
                    sync.admin_key()
            query.assert_not_called()

    def test_admin_key_supports_legacy_setting_when_file_is_absent(self):
        with tempfile.TemporaryDirectory() as directory:
            sync.ROOT = Path(directory)
            with mock.patch.object(sync.subprocess, 'check_output', return_value='legacy-secret\n') as query:
                self.assertEqual(sync.admin_key(), 'legacy-secret')
            self.assertIn("SELECT value FROM settings WHERE key='admin_api_key'", query.call_args.args[0])

    def test_admin_key_missing_has_actionable_secret_free_status(self):
        with tempfile.TemporaryDirectory() as directory:
            sync.ROOT = Path(directory)
            stderr = io.StringIO()
            with mock.patch.object(sync, 'access_token', return_value='access-secret'), \
                    mock.patch.object(sync.subprocess, 'check_output', return_value=''), \
                    contextlib.redirect_stderr(stderr):
                self.assertEqual(sync.main(), 1)
            status = json.loads((sync.ROOT / 'status.json').read_text())
            self.assertEqual(status['error'], 'AdminIntegrationKeyMissing')
            self.assertNotIn('access-secret', stderr.getvalue())

    def test_refresh_rotates_token_only_in_server_storage(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / 'mdkj.refresh').write_text('r' * 48)
            sync.ROOT = root
            with mock.patch.object(sync, 'request', return_value={
                'access_token': 'access-secret', 'refresh_token': 'rotated-secret', 'expires_in': 600,
            }) as request:
                self.assertEqual(sync.access_token(), 'access-secret')
            sent = request.call_args.args
            self.assertEqual(sent[0], 'https://mdkj.lol/api/v1/auth/refresh')
            self.assertEqual(sent[1], {'refresh_token': 'r' * 48})
            self.assertEqual((root / 'mdkj.refresh').read_text(), 'rotated-secret')
            state = json.loads((root / 'session.json').read_text())
            self.assertEqual(state['access_token'], 'access-secret')
            self.assertFalse((root / 'mdkj.refresh.tmp').exists())
            self.assertFalse((root / 'session.tmp').exists())

    def test_redirect_handler_refuses_forwarding_authorization(self):
        handler = sync.NoRedirect()
        request = __import__('urllib.request').request.Request(
            'https://mdkj.lol/api', headers={'Authorization': 'Bearer secret'})
        redirected = handler.redirect_request(request, None, 302, 'Found', {}, 'https://other.example/api')
        self.assertIsNone(redirected)
        self.assertEqual(request.get_header('Authorization'), 'Bearer secret')

    def test_completed_events_allowlists_models_status_group_and_limit(self):
        models = {'gpt-6-astra', 'gpt-6.1-sol', 'gpt-6.2-astra', 'gpt-6.2-sol', 'gpt-6.3-astra'}
        rows = []
        for model in models:
            for index in range(12):
                rows.append({'id': f'{model}-{index}', 'group_id': 62, 'status': 'completed',
                             'model': model, 'started_at': f'2026-11-09T00:{index:02}:00+08:00',
                             'html': '<p>artwork</p>'})
        rows += [
            {'id': 'wrong-group', 'group_id': 170, 'status': 'completed', 'model': 'gpt-6-astra',
             'started_at': '2026-11-09T00:59:00+08:00'},
            {'id': 'wrong-status', 'group_id': 62, 'status': 'failed', 'model': 'gpt-6-astra',
             'started_at': '2026-11-09T00:59:00+08:00'},
            {'id': 'unknown-model', 'group_id': 62, 'status': 'completed', 'model': 'gpt-6.2-sol-preview',
             'started_at': '2026-11-09T00:59:00+08:00'},
        ]
        selected = sync.completed_events(rows, 62)
        self.assertEqual(sync.MODELS, models)
        self.assertEqual(len(selected), 10 * len(models))
        for model in models:
            group = [event for event in selected if event['model'] == model]
            self.assertEqual([event['id'] for event in group],
                             [f'{model}-{index}' for index in range(11, 1, -1)])

    def test_sync_refreshes_after_401_and_imports_only_fixed_group_bindings(self):
        model_sets = {
            62: ('gpt-6.2-astra', 'gpt-6.2-sol'),
            142: ('gpt-6.2-astra', 'gpt-6.2-sol'),
            151: ('gpt-6.2-astra', 'gpt-6.2-sol'),
            216: ('gpt-6-astra', 'gpt-6.1-sol'),
            219: ('gpt-6-astra', 'gpt-6.1-sol'),
            205: ('gpt-6-astra', 'gpt-6.1-sol'),
        }
        events = {
            remote_id: [
                {'id': f'{remote_id}-{model}', 'group_id': remote_id, 'status': 'completed',
                 'model': model, 'response_model': model, 'started_at': '2026-11-09T00:00:00+08:00',
                 'finished_at': '2026-11-09T00:01:00+08:00', 'html': '<p>artwork</p>'}
                for model in models
            ]
            for remote_id, models in model_sets.items()
        }
        calls = []

        def fake_request(url, body=None, headers=None):
            if url.endswith('/svip-cards'):
                return []
            calls.append((url, body, headers))
            if url.startswith('https://mdkj.lol/api/v1/channel-monitor-v2/quality/history/'):
                if headers['Authorization'] == 'Bearer old-access':
                    raise urllib.error.HTTPError(url, 401, 'Unauthorized', {}, None)
                remote_id = int(url.split('?', 1)[0].rsplit('/', 1)[-1])
                return events[remote_id]
            return {'imported': len(body['payload']['data'])}

        with mock.patch.object(sync, 'access_token', side_effect=['old-access', 'new-access']) as token, \
                mock.patch.object(sync, 'admin_key', return_value='legacy-admin-secret'), \
                mock.patch.object(sync, 'request', side_effect=fake_request):
            result = sync.sync()

        self.assertEqual(token.call_args_list, [mock.call(), mock.call(force=True)])
        self.assertFalse(any('/quality/history/170?' in item[0] for item in calls))
        imports = [item for item in calls if item[0].startswith('http://127.0.0.1')]
        self.assertEqual([(payload['group_id'], payload['remote_group_id']) for _, payload, _ in imports],
                         [(72, 62), (237, 142), (208, 151), (252, 219), (238, 205), (253, 216)])
        self.assertTrue(all(item[2]['x-api-key'] == 'legacy-admin-secret' for item in imports))
        for _, payload, _ in imports:
            self.assertEqual(payload['source'], 'mdkj')
            self.assertEqual(payload['payload']['data'], events[payload['remote_group_id']])
        self.assertEqual([(item['group_id'], item['imported']) for item in result],
                         [(72, 2), (237, 2), (208, 2), (252, 2), (238, 2), (253, 2)])

    def test_new_upstream_404_keeps_other_imports_and_reports_partial_failure(self):
        imported_groups = []

        def fake_request(url, body=None, headers=None):
            if url.endswith('/svip-cards'):
                return []
            if body:
                imported_groups.append(body['group_id'])
                return {'imported': 1}
            remote_id = int(url.split('?', 1)[0].rsplit('/', 1)[-1])
            if remote_id == 151:
                code = 401 if headers['Authorization'] == 'Bearer old-access' else 404
                raise urllib.error.HTTPError(url, code, 'private response', {}, None)
            return [{'group_id': remote_id, 'status': 'completed', 'model': 'gpt-6-astra',
                     'started_at': '2026-11-09T00:00:00+08:00', 'finished_at': '2026-11-09T00:01:00+08:00'}]

        with tempfile.TemporaryDirectory() as directory:
            sync.ROOT = Path(directory)
            stderr = io.StringIO()
            with mock.patch.object(sync, 'access_token', side_effect=['old-access', 'new-access']) as token, \
                    mock.patch.object(sync, 'admin_key', return_value='admin-secret'), \
                    mock.patch.object(sync, 'request', side_effect=fake_request), \
                    contextlib.redirect_stderr(stderr):
                self.assertEqual(sync.main(), 1)
            status = json.loads((sync.ROOT / 'status.json').read_text())

        self.assertEqual(token.call_args_list, [mock.call(), mock.call(force=True)])
        self.assertEqual(imported_groups, [72, 237, 252, 238, 253])
        self.assertFalse(status['ok'])
        self.assertEqual(status['groups'][2], {'group_id': 208, 'error': 'HTTPError', 'http_status': 404})
        self.assertEqual([group['group_id'] for group in status['groups'] if group.get('imported')],
                         imported_groups)
        self.assertEqual(json.loads(stderr.getvalue()), status)
        for secret in ('private response', 'old-access', 'new-access', 'admin-secret'):
            self.assertNotIn(secret, stderr.getvalue())

    def test_cards_filtered_and_capped(self):
        src = sync.SVG_PREFIX + sync.base64.b64encode(b'<svg/>').decode()
        animated = sync.SVG_PREFIX + sync.base64.b64encode(b'<svg><animate/></svg>').decode()
        item = {
            'candy': [[t, 'correct'] for t in range(1, 105)] + [[105, 'invalid'], [True, 'failed']],
            'fingerprints': [{'t': t, 'state': 'match', 'prediction': 'GPT 6.3/a-b', 'bank': 'private',
                              'score': 98.6} for t in range(1, 104)] + [
                {'t': 104, 'state': 'partial', 'score': 101, 'prediction': '<html>'},
                {'t': 105, 'state': 'other'}],
            'pics': [{'t': t, 'src': src, 'motion': {}, 'id': 'private'} for t in range(1, 13)] + [
                {'t': 13, 'src': bad} for bad in (animated, src + 'a' * 196608, 'https://invalid',
                                                 sync.SVG_PREFIX + '!!!')],
        }
        cards = sync.card_signals([{'group_id': g, 'items': {'gpt-6-astra': item, 'other': item}}
                                   for g in (171, 219)])
        self.assertEqual(list(cards), [219])
        self.assertEqual(list(cards[219]), ['gpt-6-astra'])
        signals = cards[219]['gpt-6-astra']
        for field in ('candy', 'fingerprints'):
            self.assertEqual([r['t'] for r in signals[field]], list(range(104, 4, -1)))
        self.assertEqual(signals['fingerprints'][0], {'t': 104, 'state': 'partial'})
        self.assertEqual(signals['fingerprints'][1], {'t': 103, 'state': 'match',
                                                     'score': 98.6, 'prediction': 'GPT 6.3/a-b'})
        self.assertEqual(signals['pics'], [{'t': t, 'src': src} for t in range(12, 2, -1)])

    def test_history_pictures_match_model_and_skip_non_static_drawings(self):
        item = {'pics': []}
        sample = {'model': 'gpt-6-astra', 'started_at': '2026-12-31T00:00:00.700+00:00'}
        groups = {sample['model']: item}
        for body in ('<style/>', '<animate/>', '<image/>', '<use href="https://invalid"/>',
                     '<circle fill="url(https://invalid)"/>', '<rect style="transition:all"/>'):
            sync.add_history_pictures(groups, [dict(sample, html='<svg>' + body + '</svg>')])
        self.assertEqual(item['pics'], [])
        event = dict(sample, html='<svg><circle r="1"/></svg><p>outside</p>')
        sync.add_history_pictures(groups, [event, event, dict(event, model='gpt-6.1-sol')])
        self.assertEqual(len(item['pics']), 1)
        self.assertEqual(item['pics'][0]['t'], 1798675201)
        self.assertTrue(sync.static_svg(item['pics'][0]['src']))
        self.assertNotIn(b'outside', sync.base64.b64decode(item['pics'][0]['src'].split(',')[1]))

    def test_history_pictures_inline_static_svg_paint_rules(self):
        html = """<!doctype html><html><head><style>
        .line { fill:none; stroke:#203c4c; stroke-linecap:round; animation:ride 2s infinite; }
        .ink { stroke:#233847; stroke-width:5; stroke-linejoin:round; }
        .bike-frame { fill:#dd5a35; stroke:#203c4c; stroke-width:4; }
        .bad { fill:url(https://invalid.example/x); color:#f00; }
        </style></head><body><svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20">
        <g class="line"><path class="ink" d="M0 0L2 2"/></g>
        <path class="bike-frame" d="M1 1L3 3"/><path class="bad" d="M3 3L4 4"/>
        </svg></body></html>"""
        extracted = sync.extract_static_svg(html)
        self.assertIsNotNone(extracted)
        encoded = sync.SVG_PREFIX + sync.base64.b64encode(extracted.encode()).decode()
        self.assertTrue(sync.static_svg(encoded))
        root = sync.ET.fromstring(extracted)
        line = next(node for node in root.iter() if node.attrib.get('class') == 'line')
        ink = next(node for node in root.iter() if node.attrib.get('class') == 'ink')
        frame = next(node for node in root.iter() if node.attrib.get('class') == 'bike-frame')
        bad = next(node for node in root.iter() if node.attrib.get('class') == 'bad')
        self.assertEqual(line.attrib['style'], 'fill:none;stroke:#203c4c;stroke-linecap:round')
        self.assertEqual(ink.attrib['style'], 'stroke:#233847;stroke-width:5;stroke-linejoin:round')
        self.assertEqual(frame.attrib['style'], 'fill:#dd5a35;stroke:#203c4c;stroke-width:4')
        self.assertEqual(bad.attrib['style'], 'color:#f00')
        self.assertNotIn('url(https://invalid.example/x)', extracted)
        self.assertNotIn(b'animation:ride', extracted.encode())

    def test_full_card_repairs_only_the_matching_thumbnail(self):
        svg = '<svg xmlns="http://www.w3.org/2000/svg"><path class="frame" stroke="var(--ink)"/></svg>'
        src = sync.SVG_PREFIX + sync.base64.b64encode(svg.encode()).decode()
        signals = {'gpt-6-astra': {'pics': [{'t': t, 'src': src} for t in range(10, 0, -1)]}}
        event = {'model': 'gpt-6-astra', 'started_at': '1970-01-01T00:00:03.6+00:00',
                 'html': '<style>:root{--ink:#203c4c}.line, .frame{fill:none}</style><svg><broken></svg>'}
        sync.add_history_pictures(signals, [event])
        pics = signals['gpt-6-astra']['pics']
        self.assertEqual([p['t'] for p in pics], list(range(10, 0, -1)))
        self.assertEqual(sum(p['src'] == src for p in pics), 9)
        repaired = sync.base64.b64decode(pics[6]['src'].split(',')[1])
        self.assertIn(b'fill:none', repaired)
        self.assertIn(b'stroke="#203c4c"', repaired)

    def test_multiple_drawings_and_bad_markup_do_not_break_the_batch(self):
        style = '<style>:root{--ink:#123456}#bike{stroke:var(--ink)}.line{fill:none}.rim{fill:red}</style>'
        main = '<svg><svg><path class="rim line" id="bike" style="stroke:blue"/></svg></svg>'
        icon = '<svg><circle r="1"/></svg>'
        sample = {'model': 'gpt-6-astra', 'started_at': '2026-12-31T00:00:00+00:00'}
        item = {'pics': []}
        sync.add_history_pictures({sample['model']: item}, [
            dict(sample, html=style + '<svg><broken></svg>'),
            dict(sample, html=style + icon + main + icon),
        ])
        self.assertEqual(len(item['pics']), 1)
        raw = sync.base64.b64decode(item['pics'][0]['src'].split(',')[1])
        self.assertNotIn(b'circle', raw)
        self.assertIn(b'fill:red;stroke:#123456;stroke:blue', raw)

    def test_cards_once_first_batch_only(self):
        cards = [{'group_id': 62, 'items': {'gpt-6-astra': {'candy': [[123, 'incorrect']]}}}]
        events = [{'group_id': 62, 'status': 'completed', 'model': model,
                   'started_at': '2026-11-09T00:00:00+08:00', 'finished_at': '2026-11-09T00:01:00+08:00'}
                  for model in ('gpt-6-astra', 'gpt-6.1-sol') for _ in range(6)]
        with mock.patch.object(sync, 'BINDINGS', ((72, 62), (237, 142))), \
                mock.patch.object(sync, 'access_token', return_value='token'), \
                mock.patch.object(sync, 'admin_key', return_value='key'), \
                mock.patch.object(sync, 'request', side_effect=[cards, events, {'imported': 10},
                                                               {'imported': 2}, []]) as request:
            self.assertEqual(sync.sync()[0]['imported'], 12)
        calls = request.call_args_list
        self.assertEqual(len(calls), 5)
        self.assertEqual(calls[0], mock.call(sync.QUALITY + 'svip-cards', headers={
            'Authorization': 'Bearer token', 'Referer': sync.ORIGIN + '/monitor/cards'}))
        self.assertEqual(calls[2].args[1]['signals'], sync.card_signals(cards)[62])
        self.assertNotIn('signals', calls[3].args[1])

    def test_card_error_preserves_history_and_redacts(self):
        error = urllib.error.HTTPError('private', 503, 'private', {}, None)
        with mock.patch.object(sync, 'access_token', return_value='token'), \
                mock.patch.object(sync, 'admin_key', return_value='key'), \
                mock.patch.object(sync, 'request', side_effect=[error] + [[] for _ in sync.BINDINGS]):
            result = sync.sync()
        self.assertEqual(len(result), 7)
        self.assertEqual(result[0], {'endpoint': 'svip-cards', 'error': 'HTTPError', 'http_status': 503})

    def test_budget_prioritizes_three_per_model(self):
        src = sync.SVG_PREFIX + sync.base64.b64encode(b'<svg>' + b' ' * 135000 + b'</svg>').decode()
        signals = {model: {'pics': [{'t': i * 10 + t, 'src': src} for t in range(10, 0, -1)],
                           'candy': [], 'fingerprints': []} for i, model in enumerate(sync.MODELS)}
        body = {'payload': {'data': ['图' * 40000] * 10}}
        sync.attach_signals(body, signals)
        self.assertLessEqual(len(sync.encode(body)), 4 << 20)
        for model, item in body['signals'].items():
            self.assertEqual(item['pics'][:3], signals[model]['pics'][:3])
        self.assertEqual(sum(len(v['pics']) for v in body['signals'].values()), 16)

    def test_refresh_404_stops_optional_history(self):
        responses = [[], urllib.error.HTTPError('private', 401, 'private', {}, None)]
        refresh_error = urllib.error.HTTPError('private', 404, 'private', {}, None)
        with mock.patch.object(sync, 'BINDINGS', ((253, 216),)), \
                mock.patch.object(sync, 'access_token', side_effect=['token', refresh_error]), \
                mock.patch.object(sync, 'admin_key', return_value='key'), \
                mock.patch.object(sync, 'request', side_effect=responses):
            with self.assertRaises(sync.RefreshError) as caught:
                sync.sync()
        self.assertEqual(caught.exception.code, 404)

    def test_other_http_errors_still_raise(self):
        event = {'group_id': 151, 'status': 'completed', 'model': 'gpt-6-astra',
                 'started_at': '2026-11-09T00:00:00+08:00'}
        for bindings, responses, code in (
                (((72, 62),), [], 404),
                (((208, 151),), [], 403),
                (((208, 151),), [[event]], 404)):
            with self.subTest(bindings=bindings, responses=responses, code=code):
                error = urllib.error.HTTPError('https://example.invalid', code, 'error', {}, None)
                with mock.patch.object(sync, 'BINDINGS', bindings), \
                        mock.patch.object(sync, 'access_token', return_value='access-secret'), \
                        mock.patch.object(sync, 'admin_key', return_value='admin-secret'), \
                        mock.patch.object(sync, 'request', side_effect=[[], *responses, error]):
                    with self.assertRaises(urllib.error.HTTPError) as raised:
                        sync.sync()
                self.assertIs(raised.exception, error)

    def test_failure_log_and_status_do_not_include_tokens_or_artwork(self):
        with tempfile.TemporaryDirectory() as directory:
            sync.ROOT = Path(directory)
            secret_text = 'refresh-secret access-secret <private html>'
            stderr = io.StringIO()
            with mock.patch.object(sync, 'sync', side_effect=ValueError(secret_text)), \
                    contextlib.redirect_stderr(stderr):
                self.assertEqual(sync.main(), 1)
            output = stderr.getvalue() + (Path(directory) / 'status.json').read_text()
            for secret in ('refresh-secret', 'access-secret', '<private html>'):
                self.assertNotIn(secret, output)
            status = json.loads((Path(directory) / 'status.json').read_text())
            self.assertEqual(status['error'], 'ValueError')


if __name__ == '__main__':
    unittest.main()
