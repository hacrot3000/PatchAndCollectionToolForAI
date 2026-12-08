"""Docker smoke for Git and immutable installed TaskDeck files; no network or volumes."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile


def main():
    assert os.getuid() == 1000, 'expected runtime UID 1000'
    assert os.statvfs('/').f_flag & os.ST_RDONLY, 'root filesystem is not read-only'
    assert not Path('/var/run/docker.sock').exists(), 'Docker socket is exposed'
    print(subprocess.run(['git', '--version'], check=True, text=True, capture_output=True).stdout.strip())
    with tempfile.TemporaryDirectory(dir='/workspace', prefix='git-smoke-') as tmp:
        env = dict(os.environ, HOME=tmp, GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL='/dev/null')
        subprocess.run(['git', 'init', '-q', tmp], check=True, env=env)
        subprocess.run(['git', '-C', tmp, 'status', '--porcelain'], check=True, env=env, capture_output=True)
    # Attempt a write as the same non-root UID, not os.access under another identity.
    try:
        with open('/opt/taskdeck/current/.taskdeck-write-probe', 'xb'):
            pass
    except OSError as exc:
        import errno
        assert exc.errno in (errno.EROFS, errno.EACCES, errno.EPERM), f'unexpected write failure: {exc}'
    else:
        raise AssertionError('installed TaskDeck directory was writable')
    print('PASS: git init/status; TaskDeck install denied writes; rootfs read-only; no Docker socket')


if __name__ == '__main__':
    main()
