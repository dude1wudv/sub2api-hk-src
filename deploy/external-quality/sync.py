#!/usr/bin/env python3
"""Poll completed mdkj outputs. Credentials and state stay on the HK host."""
import base64
import datetime as dt
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request
import xml.etree.ElementTree as ET

ROOT = Path('/opt/sub2api-external-quality')
ORIGIN = 'https://mdkj.lol'
REQUIRED_BINDINGS = ((72, 62), (237, 142))
BINDINGS = REQUIRED_BINDINGS + ((208, 151), (252, 219), (238, 205), (253, 216))
MODELS = {'gpt-6-astra', 'gpt-6.1-sol', 'gpt-6.2-astra', 'gpt-6.2-sol', 'gpt-6.3-astra'}
MAX_BYTES = 8 << 20
MAX_IMPORT = 4 << 20
SVG_PREFIX = 'data:image/svg+xml;base64,'
QUALITY = ORIGIN + '/api/v1/channel-monitor-v2/quality/'


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


OPENER = urllib.request.build_opener(NoRedirect)


def encode(value):
    return json.dumps(value, ensure_ascii=False, separators=(',', ':'), allow_nan=False).encode()


def request(url, body=None, headers=None):
    data = None if body is None else encode(body)
    common = {'User-Agent': 'Mozilla/5.0', 'Accept': 'application/json'}
    if data is not None:
        if len(data) > MAX_IMPORT:
            raise ValueError('request size limit')
        common['Content-Type'] = 'application/json'
    common.update(headers or {})
    req = urllib.request.Request(url, data=data, headers=common)
    with OPENER.open(req, timeout=35) as response:
        raw = response.read(MAX_BYTES + 1)
    if len(raw) > MAX_BYTES:
        raise ValueError('response size limit')
    value = json.loads(raw)
    if not isinstance(value, dict) or value.get('code') != 0:
        raise ValueError('unsuccessful response envelope')
    return value['data']


def atomic_json(path, value):
    tmp = path.with_suffix('.tmp')
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, 'w') as stream:
        json.dump(value, stream)
    os.replace(tmp, path)


def access_token(force=False):
    state = ROOT / 'session.json'
    if not force and state.exists():
        saved = json.loads(state.read_text())
        if saved.get('expires_at', 0) > time.time() + 120:
            return saved['access_token']
    refresh = (ROOT / 'mdkj.refresh').read_text().strip()
    if len(refresh) < 30:
        raise ValueError('refresh credential missing')
    data = request(ORIGIN + '/api/v1/auth/refresh', {'refresh_token': refresh},
                   {'Referer': ORIGIN + '/monitor/cards'})
    if not data.get('access_token') or not data.get('refresh_token'):
        raise ValueError('invalid refresh response')
    # Persist the rotated credential before using the access token.
    tmp = ROOT / 'mdkj.refresh.tmp'
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, 'w') as stream:
        stream.write(data['refresh_token'])
    os.replace(tmp, ROOT / 'mdkj.refresh')
    atomic_json(state, {'access_token': data['access_token'],
                        'expires_at': time.time() + max(0, int(data.get('expires_in', 900)))})
    return data['access_token']


def completed_events(data, remote_id):
    if not isinstance(data, list) or len(data) > 100:
        raise ValueError('invalid history list')
    selected = []
    for model in sorted(MODELS):
        rows = [row for row in data if isinstance(row, dict)
                and row.get('group_id') == remote_id
                and row.get('status') == 'completed' and row.get('model') == model]
        rows.sort(key=lambda row: dt.datetime.fromisoformat(row['started_at']), reverse=True)
        selected.extend(rows[:10])
    return selected


class AdminIntegrationKeyMissing(ValueError):
    """The local import credential needs operator configuration."""


def admin_key():
    # Independent admin keys are hashed in the database; their plaintext stays
    # in a server-only 0600 file. Never fall back when that file is misconfigured.
    try:
        key = (ROOT / 'admin.key').read_text().strip()
    except FileNotFoundError:
        # Preserve compatibility with hosts still using the legacy global key.
        # Capture only in process memory, never logs or an on-disk export.
        key = subprocess.check_output([
            'docker', 'exec', 'sub2api-postgres', 'psql', '-X', '-At', '-U', 'sub2api',
            '-d', 'sub2api', '-c', "SELECT value FROM settings WHERE key='admin_api_key'"
        ], stderr=subprocess.DEVNULL, text=True, timeout=15).strip()
    if not key:
        raise AdminIntegrationKeyMissing('local admin integration key missing')
    return key


SVG_ELEMENTS = set("""svg g defs path circle rect ellipse line polyline polygon text tspan textPath title desc
    linearGradient radialGradient stop clipPath mask pattern use symbol marker filter feGaussianBlur
    feOffset feBlend feMerge feMergeNode feColorMatrix feDropShadow feFlood feComposite feTurbulence
    feDisplacementMap""".split())


def static_svg(src):
    if not isinstance(src, str) or len(src) > 192 << 10 or not src.startswith(SVG_PREFIX):
        return False
    try:
        raw = base64.b64decode(src[len(SVG_PREFIX):], validate=True).decode('utf-8')
        if '<!DOCTYPE' in raw or re.search(r'<\?(?!xml\s)', raw):
            return False
        svg = ET.fromstring(raw)
    except (ValueError, ET.ParseError):
        return False
    if svg.tag not in ('svg', '{http://www.w3.org/2000/svg}svg'):
        return False
    for node in svg.iter():
        if node.tag.removeprefix('{http://www.w3.org/2000/svg}') not in SVG_ELEMENTS:
            return False
        for key, value in node.attrib.items():
            name = key.split('}')[-1].lower()
            value = value.lower().strip()
            if name.startswith('on') or name == 'base' or (name == 'href' and not value.startswith('#')):
                return False
            if any(x in value for x in ('\\', '@', '/*', 'javascript:', 'animation', 'transition')):
                return False
            if any(not part.lstrip(" '\"").startswith('#') for part in value.split('url(')[1:]):
                return False
    return True


def add_history_pictures(signals, events):
    # The cards feed may omit thumbnails for non-default models. Only take
    # static drawings from the corresponding completed event, never run HTML.
    for event in events:
        item = signals.get(event['model'])
        if not item or len(item['pics']) >= 10 or not isinstance(event.get('html'), str):
            continue
        t = int(dt.datetime.fromisoformat(event['started_at']).timestamp() + 0.5)
        if any(pic['t'] == t for pic in item['pics']):
            continue
        html = event['html']
        start = re.search(r'<svg\b', html)
        end = html.rfind('</svg>')
        if not start or end < start.end():
            continue
        svg = html[start.start():end + 6]
        if 'xmlns=' not in svg.partition('>')[0]:
            svg = svg.replace('<svg', '<svg xmlns="http://www.w3.org/2000/svg"', 1)
        src = SVG_PREFIX + base64.b64encode(svg.encode()).decode('ascii')
        if static_svg(src):
            item['pics'].append({'t': t, 'src': src})


def timestamp(t):
    return type(t) is int and 0 < t < 10**10


def model_signals(item):
    def rows(key):
        values = item.get(key)
        return values if isinstance(values, list) else []

    candy = [{'t': pair[0], 'state': pair[1]} for pair in rows('candy')
             if isinstance(pair, list) and len(pair) == 2 and timestamp(pair[0])
             and pair[1] in ('correct', 'incorrect', 'failed')]
    fingerprints = []
    for row in rows('fingerprints'):
        if not isinstance(row, dict) or not timestamp(row.get('t')) or row.get('state') not in (
                'match', 'different', 'running', 'partial', 'failed'):
            continue
        entry = {'t': row['t'], 'state': row['state']}
        prediction, score = row.get('prediction'), row.get('score')
        if isinstance(prediction, str) and re.fullmatch(r'[A-Za-z0-9._ /-]{1,128}', prediction.strip()):
            entry['prediction'] = prediction.strip()
        if type(score) in (float, int) and 0 <= score <= 100:
            entry['score'] = score
        fingerprints.append(entry)
    pics = []
    candidates = (row for row in rows('pics') if isinstance(row, dict) and timestamp(row.get('t')))
    for row in sorted(candidates, key=lambda r: -r['t']):
        if static_svg(row.get('src')):
            pics.append({'t': row['t'], 'src': row['src']})
            if len(pics) == 10:
                break
    return {'candy': sorted(candy, key=lambda r: -r['t'])[:100],
            'fingerprints': sorted(fingerprints, key=lambda r: -r['t'])[:100], 'pics': pics}


def card_signals(cards):
    if not isinstance(cards, list):
        raise ValueError('invalid card list')
    allowed = {remote for _, remote in BINDINGS}
    groups = {}
    for card in cards:
        if not isinstance(card, dict) or type(card.get('group_id')) is not int or card['group_id'] not in allowed:
            continue
        items = card.get('items')
        if isinstance(items, dict):
            groups[card['group_id']] = {model: model_signals(items[model]) for model in sorted(MODELS)
                                        if isinstance(items.get(model), dict)}
    return groups


def attach_signals(body, signals):
    # Reserve the exact envelope size, then fill each model's newest three first.
    body['signals'] = {model: dict(item, pics=[]) for model, item in signals.items()}
    remaining = MAX_IMPORT - len(encode(body))
    candidates = [(i >= 3, -pic['t'], model, pic) for model, item in signals.items()
                  for i, pic in enumerate(item['pics'])]
    for _, _, model, pic in sorted(candidates, key=lambda row: row[:3]):
        pics = body['signals'][model]['pics']
        size = len(encode(pic)) + bool(pics)
        if size <= remaining:
            pics.append(pic)
            remaining -= size


class RefreshError(RuntimeError):
    pass


def sync():
    token = access_token()
    key = admin_key()
    if not key:
        raise AdminIntegrationKeyMissing('local admin integration key missing')

    summaries = []

    missing = object()

    def upstream(path, optional_group=None):
        nonlocal token
        for attempt in range(2):
            try:
                return request(QUALITY + path, headers={'Authorization': 'Bearer ' + token,
                                                       'Referer': ORIGIN + '/monitor/cards'})
            except urllib.error.HTTPError as error:
                if error.code == 404 and optional_group is not None:
                    summaries.append({'group_id': optional_group, 'error': type(error).__name__, 'http_status': 404})
                    return missing
                if error.code != 401 or attempt:
                    raise
            # A refresh error must stop the run, even for optional endpoints.
            try:
                token = access_token(force=True)
            except (OSError, ValueError) as error:
                failure = RefreshError()
                failure.code = getattr(error, 'code', None)
                raise failure from error

    try:
        groups = card_signals(upstream('svip-cards'))
    except (OSError, ValueError) as error:
        groups = {}
        summaries.append({'endpoint': 'svip-cards', 'error': type(error).__name__,
                          'http_status': getattr(error, 'code', None)})
    for local_id, remote_id in BINDINGS:
        path = f'history/{remote_id}?include_status=1&timezone=Etc%2FGMT%2B7'
        data = upstream(path, None if (local_id, remote_id) in REQUIRED_BINDINGS else local_id)
        if data is missing:
            continue
        events = completed_events(data, remote_id)
        del data
        imported = 0
        # Each batch stays below the application's 4 MiB import limit.
        for offset in range(0, len(events), 10):
            payload = {'source': 'mdkj', 'group_id': local_id, 'remote_group_id': remote_id,
                       'payload': {'code': 0, 'data': events[offset:offset + 10]}}
            if offset == 0 and groups.get(remote_id):
                add_history_pictures(groups[remote_id], events)
                attach_signals(payload, groups[remote_id])
            result = request('http://127.0.0.1:8080/api/v1/admin/channel-monitor-v2/external-quality/import',
                             payload, {'x-api-key': key})
            imported += result['imported']
        summaries.append({'group_id': local_id, 'received': len(events), 'imported': imported,
                          'latest_test_at': max((e['finished_at'] for e in events), default=None)})
    return summaries


def main():
    os.umask(0o077)
    ROOT.mkdir(mode=0o700, parents=True, exist_ok=True)
    try:
        groups = sync()
        ok = all('error' not in group for group in groups)
        time_field = 'synced_at' if ok else 'attempted_at'
        state = {'ok': ok, time_field: dt.datetime.now(dt.timezone.utc).isoformat(), 'groups': groups}
        atomic_json(ROOT / 'status.json', state)
        print(json.dumps(state), file=sys.stdout if ok else sys.stderr)
        return 0 if ok else 1
    except Exception as error:
        # Exception bodies/URLs can contain credentials; log class/status only.
        state = {'ok': False, 'attempted_at': dt.datetime.now(dt.timezone.utc).isoformat(),
                 'error': type(error).__name__, 'http_status': getattr(error, 'code', None)}
        atomic_json(ROOT / 'status.json', state)
        print(json.dumps(state), file=sys.stderr)
        return 1


if __name__ == '__main__':
    sys.exit(main())
