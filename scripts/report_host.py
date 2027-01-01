"""Summarize check_host.py JSON lines. Never infer uptime during missing samples."""
import argparse
from collections import Counter
import json
import math
import re
from datetime import datetime
from pathlib import Path

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('report', type=Path)
parser.add_argument('--interval', type=int, default=60)
parser.add_argument('--hours', type=float, default=72)
parser.add_argument('--locked', action='store_true', help='Require a single installation and locked samples')
parser.add_argument('--apk-sha256', help='Expected candidate digest for a locked run')
args = parser.parse_args()
if args.apk_sha256 and (not args.locked or not re.fullmatch('[a-fA-F0-9]{64}', args.apk_sha256)):
    parser.error('Supply a SHA-256 digest with --locked')
rows = [json.loads(line) for line in args.report.read_text().splitlines() if line.strip()]
if not rows or args.interval < 1 or not math.isfinite(args.hours) or args.hours <= 0:
    parser.error('A nonempty report and positive duration and interval are required')
times = [datetime.fromisoformat(r['utc']) for r in rows]
gaps = [(b-a).total_seconds() for a,b in zip(times,times[1:])]
duration = (times[-1]-times[0]).total_seconds()
expected = math.ceil(args.hours*3600/args.interval)+1
tolerance = max(1, args.interval * .1)
def valid_gap(seconds):
    return (type(seconds) in (int, float) and math.isfinite(seconds)
            and seconds > 0 and abs(seconds - args.interval) <= tolerance)

# Compare wall and monotonic clocks when the sampler recorded both.
regular = [valid_gap(g) and valid_gap(row.get('gap_seconds', None if args.locked else g))
           for g, row in zip(gaps, rows[1:])]
irregular = regular.count(False)
print(f'{len(rows)}/{expected} samples, {duration/3600:.3f} hours, {irregular} irregular intervals')
good = len(rows)>=expected and duration>=args.hours*3600-1 and not irregular
for name in ('controller','debian','gitea'):
    ok = sum(r[name] is True for r in rows)
    print(f'{name}: {ok}/{len(rows)} successful ({ok/len(rows):.2%} observed)')
    good &= ok/len(rows)>=.99
    if ok < len(rows):
        last_success = max((i for i, row in enumerate(rows) if row[name] is True), default=-1)
        if last_success != len(rows)-1:
            print(f'  Recovery unconfirmed at end of run ({len(rows)-1-last_success} trailing failures)')
            good = False
        else:
            print('  Recovered by the final sample')
if args.locked:
    locked = sum(r.get('locked') is True for r in rows)
    consistent = True
    expected_hash = (args.apk_sha256 or '').lower()
    checkpoints = set(range(0, len(rows), 60)) | {len(rows)-1}
    matches = bool(expected_hash) and all(
        r.get('apk_sha256') == expected_hash
        for i,r in enumerate(rows) if i in checkpoints or 'apk_sha256' in r)
    print(f'Candidate APK matches expected digest at all {len(checkpoints)} checkpoints: {matches}')
    if not expected_hash:
        print('Missing --apk-sha256 for candidate verification')
    consistent &= matches
    for field in ('boot', 'installation', 'apk_stat', 'app_pid'):
        values = [r.get(field) for r in rows]
        if field == 'app_pid':
            valid = [type(v) is int and v > 0 for v in values]
        else:
            valid = [isinstance(v, str) and bool(v.strip()) for v in values]
        observations = [(time, value) for time, value, ok in zip(times, values, valid) if ok]
        changes = [time.isoformat() for (_, old), (time, new)
                   in zip(observations, observations[1:]) if old != new]
        consistent &= all(valid) and not changes
        print(f'{field}: {len(changes)} observed changes, {valid.count(False)} missing or invalid')
        for when in changes:
            print(f'  Change first observed: {when}')
    longest = streak = 0
    for i, row in enumerate(rows):
        if i and not regular[i-1]:
            streak = 0
        streak = streak + 1 if row.get('locked') is True else 0
        longest = max(longest, streak)
    print(f'Longest consecutive locked sequence: {longest} samples')
    sources = Counter()
    for row in rows:
        power = row.get('power')
        if (isinstance(power, list)
                and all(v in ('AC', 'USB', 'Wireless', 'Dock') for v in power)
                and len(set(power)) == len(power)):
            sources['+'.join(sorted(power)) or 'Battery'] += 1
    complete = sum(sources.values()) == len(rows)
    print('Power samples:', ', '.join(f'{k}={v}' for k, v in sorted(sources.items())))
    for field in ('disk_free_mb', 'battery_pct', 'temp_c'):
        values = [r.get(field) for r in rows]
        observed = [v for v in values if type(v) in (int, float) and math.isfinite(v)]
        if field == 'battery_pct':
            observed = [v for v in observed if 0 <= v <= 100]
        if field == 'disk_free_mb':
            observed = [v for v in observed if v >= 0]
        if observed:
            print(f'{field}: {min(observed)} to {max(observed)} ({len(observed)} observations)')
        complete &= len(observed) == len(rows)
    print(f'{locked}/{len(rows)} locked, stable host and process {consistent}, telemetry complete {complete}')
    good &= locked == len(rows) and consistent and complete
print('Sampling targets met. Review lock state and recovery separately.' if good else 'Incomplete or below target')
raise SystemExit(0 if good else 1)
