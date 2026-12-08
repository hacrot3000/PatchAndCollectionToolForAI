"""Disposable-container test of both built-in CLI update flags.

Run only inside the guarded smoke image with network=none and writable
throwaway /workspace and /tmp mounts; never points at a real project.
"""
import os
from pathlib import Path
import subprocess
import tempfile


def main():
    assert os.getuid() == 1000
    with tempfile.TemporaryDirectory(dir='/workspace', prefix='update-guard-') as tmp:
        root = Path(tmp)
        (root / '.vscode').mkdir()
        (root / '.vscode' / 'tasks.json').write_text('{"version":"2.0.0","tasks":[]}', encoding='utf-8')
        env = dict(os.environ, HOME=tmp, TASKDECK_APP_DIR=str(root / 'app'),
                   TASKDECK_INSTALL_DIR=str(root / 'bin'), XDG_RUNTIME_DIR='/tmp')
        for flag in ('--self-update', '--self-update-auto'):
            result = subprocess.run(['/usr/local/bin/taskdeck', '--workspace', tmp, flag],
                                    env=env, stdin=subprocess.DEVNULL, text=True,
                                    capture_output=True, timeout=20)
            assert result.returncode != 0, f'{flag} unexpectedly succeeded'
            assert 'container self-update disabled; update from host' in result.stderr, (flag, result.stderr)
            assert not (root / 'app').exists(), f'{flag} created an app directory'
            assert not (root / 'bin').exists(), f'{flag} created an install directory'
        print('PASS: both CLI update flags denied with writable alternate paths')


if __name__ == '__main__':
    main()
