"""Verify per-project container mounts on a disposable host.

Mirrors taskdeck-projects.py bindings(): project writable, /etc/taskdeck
read-only, root filesystem read-only, no Docker socket, no other project.
Run as the unprivileged UID that owns the fixture (not root).
"""
import json
import os
from pathlib import Path
import subprocess
import tempfile


IMAGE = os.environ.get('TASKDECK_TEST_IMAGE', 'taskdeck-projects:upstream-main-check')
NAME = 'td-mount-check'
UID = os.getuid()
GID = os.getgid()


def docker(*args, check=True):
    result = subprocess.run(['docker', *args], text=True, capture_output=True)
    if check and result.returncode != 0:
        raise SystemExit(f'docker {args} failed\n{result.stdout}\n{result.stderr}')
    return result


def main():
    if UID == 0:
        raise SystemExit('run as the unprivileged owner of the fixture directories')
    with tempfile.TemporaryDirectory(prefix='td-mounts-') as tmp:
        root = Path(tmp)
        project = root / 'project'
        conf = root / 'conf'
        data = root / 'data'
        other = root / 'other-project'
        for path in (project, conf, data, other):
            path.mkdir(mode=0o700)
        (conf / 'server.ini').write_text(
            '[server]\nprotocol = https\nbind = 0.0.0.0\nport = 42881\n'
            'advertise_host = localhost\nopen_browser = false\n\n'
            '[shared_server]\nenabled = true\nproject_id = mount-check\n'
            'identity_db = /var/lib/taskdeck/identity/identity.db\n', encoding='utf-8')
        os.chmod(conf / 'server.ini', 0o600)
        docker('run', '-d', '--name', NAME,
               '--user', f'{UID}:{GID}',
               '--init', '--read-only', '--cap-drop=ALL', '--security-opt=no-new-privileges:true',
               '--pids-limit=256', '--memory=1g', '--log-driver=local',
               '--tmpfs=/tmp:rw,noexec,nosuid,nodev,mode=1777,size=128m',
               '--mount', f'type=bind,src={project},dst=/workspace,bind-recursive=disabled',
               '--mount', f'type=bind,src={conf},dst=/etc/taskdeck,readonly,bind-recursive=disabled',
               '--mount', f'type=bind,src={data},dst=/var/lib/taskdeck,bind-recursive=disabled',
               IMAGE, '--serve', '--no-browser')
        try:
            info = json.loads(docker('inspect', NAME).stdout)[0]
            assert info['HostConfig']['ReadonlyRootfs'] is True, 'root filesystem is not read-only'
            mounts = {(m['Destination'], m.get('RW', True)) for m in info['Mounts']}
            assert ('/workspace', True) in mounts, mounts
            assert ('/etc/taskdeck', False) in mounts, mounts
            assert ('/var/lib/taskdeck', True) in mounts, mounts
            assert all(str(other) not in m['Source'] for m in info['Mounts']), 'another project is mounted'
            assert not any('docker.sock' in m['Source'] for m in info['Mounts']), 'Docker socket mounted'
            script = ('test -w /workspace || exit 11; '
                      'test ! -w /etc/taskdeck || exit 12; '
                      'test ! -w /opt/taskdeck/current || exit 13; '
                      'test ! -e /var/run/docker.sock || exit 14; '
                      'printf probe > /workspace/.mount-check; cat /workspace/.mount-check')
            probe = docker('exec', '-u', f'{UID}:{GID}', NAME, '/bin/sh', '-ec', script)
            assert probe.stdout.strip() == 'probe', probe.stdout
            denied = docker('exec', '-u', f'{UID}:{GID}', NAME, '/bin/sh', '-ec',
                            'printf x > /etc/taskdeck/attack', check=False)
            assert denied.returncode != 0, 'config directory accepted a write'
            print('PASS: project writable; /etc/taskdeck and install read-only; no Docker socket; no other project')
        finally:
            docker('rm', '-f', NAME, check=False)


if __name__ == '__main__':
    main()
