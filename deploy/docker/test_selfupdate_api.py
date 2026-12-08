"""Docker-only API regression for the immutable fleet image; no published port."""
import importlib.util
import json
import os
import secrets
import subprocess
from pathlib import Path

spec = importlib.util.spec_from_file_location('fixture', '/opt/taskdeck/projects-smoke.py')
fixture = importlib.util.module_from_spec(spec)
spec.loader.exec_module(fixture)

def main():
    password = secrets.token_urlsafe(30)
    subprocess.run([fixture.ENTRYPOINT, '--shared-admin-bootstrap', 'smoke-admin',
                    '--shared-admin-password-stdin'], input=password + '\n', text=True,
                   check=True, timeout=60)
    proc = fixture.start()
    try:
        status, _, cookie = fixture.request('/api/auth/login', 'POST',
                                            {'username': 'smoke-admin', 'password': password})
        assert status == 200 and cookie, 'fixture admin login failed'
        cookie = cookie.split(';', 1)[0]
        path = '/api/state/tasks?scope=self-update&action=start'
        status, body, _ = fixture.request(path, 'POST', {}, cookie)
        assert status == 403 and b'container self-update disabled; update from host' in body, (status, body)
        print('PASS: authenticated self-update start was denied by container backend')
    finally:
        fixture.stop(proc)

if __name__ == '__main__':
    main()
