"""Bind local development evidence to the 26 catalogue entries without exporting log contents."""
import argparse
from hashlib import sha256
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
# Suggested editorial takes only. A shared capture does not prove a specific assertion.
TAKES = {
    "Debian": "Linux", "Alpine": "Linux", "Ubuntu": "Linux",
    "Gitea": "Gitea recovery", "code-server": "Code-server-restored",
    "PostgreSQL": "Databases", "Redis": "Databases", "Mosquitto": "Databases",
    "Node-RED": "Node-RED English flow", "Home Assistant": "Home Assistant Restored light test",
    "AdGuard Home": "DNS-LAN", "Pi-hole": "Pi-hole LAN DNS", "WireGuard": "WireGuard failover and revocation",
    "Nextcloud": "Nextcloud", "Syncthing": "Syncthing restored", "File Browser": "File Browser",
    "Immich": "Immich restored restart", "PhotoPrism": "PhotoPrism recovery",
    "Jellyfin": "Jellyfin Astra restored playback", "Navidrome": "Navidrome",
    "Audiobookshelf": "Audiobookshelf Playback resume", "llama.cpp": "llama.cpp",
    "Open WebUI": "Open WebUI", "Vaultwarden": "Vaultwarden Stock image lock and unlock",
    "Uptime Kuma": "Kuma isolated recovery", "Grafana": "Grafana Restored",
}


def digest(path):
    if not path.is_file() or path.stat().st_size == 0:
        raise ValueError(f"Missing or empty file {path.name}")
    result = sha256()
    with path.open('rb') as stream:
        for chunk in iter(lambda: stream.read(1024 * 1024), b''):
            result.update(chunk)
    return result.hexdigest()


def report(record, logs, trailer):
    table = record.read_text().split('## Catalogue\n', 1)[1].split('## Additional guest', 1)[0]
    clips = {}
    for line in (trailer / 'Reports/v1-media.md').read_text().splitlines():
        match = re.fullmatch(r'\| (Mac/\d{8}-\d{6}-([^/|]+)\.webm) \| [^|]+ \| [^|]+ \| ([a-f0-9]{64}) \|', line)
        if match:
            name, title, checksum = match.groups()
            clips.setdefault(title, []).append((name, checksum))
    indexed = {name: checksum for group in clips.values() for name,checksum in group}
    rows, evidence = {}, {}
    for row in table.splitlines():
        if not row.startswith('| ') or row.startswith(('| App |', '| ---')):
            continue
        app, observed, refs = [cell.strip() for cell in row.strip('|').split('|')]
        if app in rows or app not in TAKES or not observed:
            raise ValueError(f"Invalid or duplicate catalogue entry {app}")
        files = sorted(set(re.findall(r'[\w.-]+\.log\b', refs)))
        if not files or TAKES[app] not in clips:
            raise ValueError(f"Missing log reference or recording for {app}")
        for name in files:
            evidence[name] = digest(logs / name)
        # Explicit takes keep successful runs separate from later failed attempts.
        extra = re.findall(r'Mac/\d{8}-\d{6}-[^/|,]+?\.webm\b', refs)
        for clip in extra:
            if clip not in indexed or digest(trailer / clip) != indexed[clip]:
                raise ValueError(f"Unverified additional recording for {app}")
            evidence[clip] = indexed[clip]
        take, expected = max(clips[TAKES[app]])
        actual = digest(trailer / take)
        if actual != expected:
            raise ValueError(f"Recording changed for {app}")
        evidence[take] = actual
        rows[app] = f"| {app} | {', '.join(files)} | {', '.join([take,*extra])} |"
    if rows.keys() != TAKES.keys():
        raise ValueError(f"Missing applications {sorted(TAKES.keys() - rows.keys())}")
    return '\n'.join([
        '# Catalogue evidence inventory', '',
        '**Release on hold.** REDMAGIC Astra NP05J, Android 16, ARM64. Mixed development builds.',
        'See [observations and limitations](v1-current.md#catalogue). All rows await a frozen candidate run.',
        'Hashes identify private files only. Suggested Mac takes may cover multiple services and require editorial review.',
        'Keep raw logs and recordings private. Log names are relative to .droidve-work/v1 and clips to DroidVE-Trailer.',
        '', '| Application | Development logs | Suggested take |', '| --- | --- | --- |',
        *[rows[key] for key in TAKES], '', '## SHA-256', '', '```text',
        *[f'{value}  {name}' for name, value in sorted(evidence.items())], '```', ''])


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--trailer', type=Path, default=ROOT.parent / 'DroidVE-Trailer')
    parser.add_argument('--check', action='store_true', help='Compare against the reviewed inventory')
    args = parser.parse_args()
    output = report(ROOT / 'docs/v1-current.md', ROOT / '.droidve-work/v1', args.trailer)
    if args.check:
        if output != (ROOT / 'docs/v1-evidence.md').read_text():
            sys.exit('Evidence inventory changed. Review before replacing it.')
        print('26 development rows reconciled. Release acceptance pending.')
    else:
        sys.stdout.write(output)
