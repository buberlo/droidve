"""Synthetic shelf-test reports. Never use these as device acceptance evidence."""
from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


class ShelfReport(unittest.TestCase):
    def setUp(self):
        start = datetime(2026, 1, 1, tzinfo=timezone.utc)
        self.rows = [dict(utc=(start + timedelta(minutes=i)).isoformat(),
                          controller=True, debian=True, gitea=True, locked=True,
                          apk_stat='1:2:3:4:5', apk_sha256='a'*64, app_pid=102, boot='first', installation='one',
                          disk_free_mb=6000, battery_pct=80, temp_c=32, power=['USB'],
                          gap_seconds=60) for i in range(121)]

    def report(self, expected):
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / 'fixture.jsonl'
            path.write_text(''.join(json.dumps(r)+'\n' for r in self.rows))
            result = subprocess.run([sys.executable, Path(__file__).with_name('report_host.py'),
                                     path, '--hours', '2', '--locked', '--apk-sha256', 'a'*64], text=True, capture_output=True)
            self.assertEqual(result.returncode, expected, result.stdout + result.stderr)
            self.assertFalse(result.stderr)
            return result.stdout

    def test_apk_identity(self):
        for i, row in enumerate(self.rows):
            if i % 60:
                del row['apk_sha256']
        self.report(0)
        self.rows[32]['apk_stat'] = '1:2:3:4:6'
        self.report(1)
        self.rows[32]['apk_stat'] = self.rows[0]['apk_stat']
        self.rows[60]['apk_sha256'] = 'b'*64
        self.report(1)
        del self.rows[60]['apk_sha256']
        self.report(1)

    def test_recovery(self):
        self.report(0)
        self.rows[-1]['debian'] = False
        self.assertIn('Recovery unconfirmed', self.report(1))
        self.rows[-1]['debian'] = True
        self.rows[-2]['debian'] = False
        self.assertIn('Recovered', self.report(0))
        self.rows[5]['debian'] = False
        self.report(1)

    def test_power_and_restart_evidence(self):
        self.rows[0]['power'] = []
        self.assertIn('Battery=1, USB=120', self.report(0))
        for power in (['USB', 'USB'], ['unknown'], [None], [[]]):
            self.rows[0]['power'] = power
            self.report(1)
        self.rows[0]['power'] = ['AC']
        del self.rows[-2]['app_pid']
        self.rows[-1]['app_pid'] = 200
        result = self.report(1)
        self.assertIn('app_pid: 1 observed changes', result)
        self.assertIn(self.rows[-1]['utc'], result)

    def test_spliced_sampler_runs(self):
        del self.rows[60]['gap_seconds']
        self.assertIn('1 irregular intervals', self.report(1))

    def test_continuity(self):
        for field, value in [('locked', False), ('app_pid', 103), ('boot', 'second'),
                             ('installation', 'two'), ('temp_c', None), ('disk_free_mb', -1),
                             ('battery_pct', 101), ('power', None), ('gap_seconds', 124)]:
            with self.subTest(field=field):
                old = self.rows[60][field]
                self.rows[60][field] = value
                result = self.report(1)
                if field == 'locked':
                    self.assertIn('sequence: 60 samples', result)
                self.rows[60][field] = old


if __name__ == '__main__':
    unittest.main()
