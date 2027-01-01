"""Host tests for the opt-in guest protocol, using an in-memory serial link."""
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('exchange', Path(__file__).with_name('droidve-exchange.py'))
guest = importlib.util.module_from_spec(spec)
spec.loader.exec_module(guest)


class Link:
    def __init__(self, action, name, data=b'', size=None):
        header = dict(Action=action, Name=name, Size=len(data) if size is None else size)
        stream = io.BytesIO(json.dumps(header).encode()+b'\n'+data)
        self.read, self.readline = stream.read, stream.readline
        self.response = io.BytesIO()

    def write(self, data):
        return self.response.write(data[:31])


def exchange(*args, **kwargs):
    link = Link(*args, **kwargs)
    guest.serve(guest.Port(link))
    return link.response.getvalue()


class ExchangeTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        guest.root = Path(folder.name)

    def test_roundtrip(self):
        payload = bytes(range(256))*257
        self.assertEqual(exchange('send','probe',payload), b'0\n65792\n')
        self.assertEqual(exchange('receive','probe'), b'65792\n'+payload)
        with self.assertRaises(FileExistsError):
            exchange('send','probe',b'changed')

    def test_partial(self):
        with self.assertRaises(EOFError):
            exchange('send','partial',b'1',20)
        self.assertFalse((guest.root/'partial').exists())

    def test_name(self):
        with patch.object(guest, 'windows', True):
            for name in ['../bad', 'NUL', 'COM1.txt', 'lpt3', 'disk.', 'file:stream']:
                with self.assertRaises(ValueError):
                    exchange('send',name)

    def test_paste_is_data(self):
        payload = 'Grüße $env:PATH'.encode()
        with patch.object(guest, 'windows', True), patch.dict(guest.os.environ, SystemRoot='C:/Windows'), \
             patch.object(guest.shutil, 'which', return_value=True), patch.object(guest.subprocess,'run') as run:
            exchange('paste','clipboard',payload)
            self.assertEqual(run.call_args.kwargs['input'],payload)
            self.assertNotIn('PATH',run.call_args.args[0][-1])


if __name__ == '__main__':
    unittest.main()
