"""Exercise the host menu with a fake backend and PTY; no Docker/project mutations."""
import os
from pathlib import Path
import pty
import select
import subprocess
import tempfile
import time
import unittest

SOURCE = Path(__file__).with_name('manager.sh')


class MenuTest(unittest.TestCase):
    def test_menu_and_cancel_without_mutation(self):
        if os.geteuid() != 0:
            self.skipTest('menu explicitly requires host root; run in disposable container')
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            manager = root / 'manager.sh'
            manager.write_bytes(SOURCE.read_bytes())
            (root / 'taskdeck-projects.py').write_text('# fake backend\n')
            fake = root / 'bin'
            fake.mkdir()
            log = root / 'calls'
            for name, code in {
                'python3': '#!/bin/sh\nprintf "%s\\n" "$@" >> "$CALL_LOG"\nprintf "BACKEND_DONE\\n"\n',
                'docker': '#!/bin/sh\nprintf "DOCKER_CALLED\\n" >> "$CALL_LOG"\n',
            }.items():
                path = fake / name
                path.write_text(code)
                path.chmod(0o700)
            env = dict(os.environ, PATH=str(fake) + ':/usr/bin:/bin', CALL_LOG=str(log),
                       HOME=str(root), LANG='C.UTF-8', LC_ALL='C.UTF-8', TERM='dumb',
                       TEST_FAKE_PYTHON=str(fake / 'python3'), TEST_FAKE_DOCKER=str(fake / 'docker'),
                       BASH_ENV=str(root / 'bash-env'))
            (root / 'bash-env').write_text('hash -p "$TEST_FAKE_PYTHON" python3\nhash -p "$TEST_FAKE_DOCKER" docker\n')
            master, slave = pty.openpty()
            proc = subprocess.Popen(['bash', str(manager)], stdin=slave, stdout=slave, stderr=slave, env=env)
            os.close(slave)
            data = bytearray()
            def wait_for(text):
                expected = text.encode()
                until = time.monotonic() + 8
                while expected not in data and time.monotonic() < until:
                    ready, _, _ = select.select([master], [], [], 0.1)
                    if ready:
                        try: data.extend(os.read(master, 8192))
                        except OSError: break
                self.assertIn(expected, data, data.decode(errors='replace')[-2000:])
                end = data.index(expected) + len(expected)
                del data[:end]
            def send(value): os.write(master, value)
            try:
                wait_for('Số đang nhập:')
                send(b'1\n')
                wait_for('BACKEND_DONE')
                self.assertEqual(log.read_text().splitlines(), [str(root / 'taskdeck-projects.py'), 'list'])
                wait_for('Nhấn Enter')
                send(b'\n')
                wait_for('Số đang nhập:')
                send(b'5\n')
                wait_for('Tên project, hoặc để trống')
                send(b'\n')
                wait_for('tiếp tục?')
                send(b'n\n')
                wait_for('Đã hủy.')
                self.assertEqual(log.read_text().splitlines(), [str(root / 'taskdeck-projects.py'), 'list'])
                wait_for('Nhấn Enter')
                send(b'\n')
                wait_for('Số đang nhập:')
                send(b'\x1b[B')
                time.sleep(0.2)
                send(b'\x1b[A')
                time.sleep(0.2)
                send(b'\n')
                wait_for('BACKEND_DONE')
                self.assertEqual(log.read_text().splitlines(), [str(root / 'taskdeck-projects.py'), 'list'] * 2)
                wait_for('Nhấn Enter')
                send(b'\n')
                wait_for('Số đang nhập:')
                send(b'0\n')
                self.assertEqual(proc.wait(timeout=5), 0)
            finally:
                if proc.poll() is None:
                    proc.kill()
                    proc.wait()
                os.close(master)


if __name__ == '__main__':
    unittest.main()
