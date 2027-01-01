"""Regression tests for an interrupted Mac storage export."""
import contextlib
import socket
import threading
import unittest

from storage_peer import relay
from websocket import WebSocketConnectionClosedException


class StorageRelayTest(unittest.TestCase):
    def test_disconnect(self):
        for fault in ('reader', 'writer', 'disk_eof'):
            with self.subTest(fault=fault), self.pair() as pair:
                relay_socket, disk = pair
                failed = threading.Event()

                class Peer:
                    def recv(self):
                        if fault != 'reader' and not failed.wait(2):
                            raise AssertionError('The writer did not unblock the receiver')
                        raise WebSocketConnectionClosedException('lost connection')

                    def abort(self):
                        failed.set()

                    def send_binary(self, data):
                        raise BrokenPipeError('failed write')

                if fault == 'disk_eof':
                    disk.shutdown(socket.SHUT_WR)
                    relay(Peer(), relay_socket)
                else:
                    if fault == 'writer':
                        disk.sendall(b'reply')
                    expected = BrokenPipeError if fault == 'writer' else WebSocketConnectionClosedException
                    with self.assertRaises(expected):
                        relay(Peer(), relay_socket)
                self.assertEqual(failed.is_set(), fault != 'reader')
                # export() owns the socket. macOS can return ENOTCONN from
                # shutdown after disk EOF, so the peer sees EOF on close.
                relay_socket.close()
                self.assertEqual(disk.recv(1), b'')

    @contextlib.contextmanager
    def pair(self):
        left, right = socket.socketpair()
        with left, right:
            left.settimeout(4)
            right.settimeout(4)
            yield left, right


if __name__ == '__main__':
    unittest.main()
