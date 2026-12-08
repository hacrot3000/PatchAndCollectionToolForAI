"""Docker integration smoke: use only disposable state, without publishing ports."""
import http.client
import json
import os
from pathlib import Path
import secrets
import ssl
import subprocess
import time


ENTRYPOINT = '/usr/local/bin/taskdeck-project-entrypoint'
BASE_URL = 'https://localhost:42881'
PORT = 42881
INI = Path('/etc/taskdeck/server.ini')
DB = Path('/var/lib/taskdeck/identity/identity.db')
WORKSPACE = Path('/workspace')
HISTORY = WORKSPACE / 'artifacts' / 'smoke-history.txt'
# The test uses TaskDeck's self-signed certificate and runs with --network=none.
TLS = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
TLS.check_hostname = False
TLS.verify_mode = ssl.CERT_NONE


def check(ok, message):
    if not ok:
        raise RuntimeError(message)


def request(path, method='GET', payload=None, cookie=None):
    headers = {'Origin': BASE_URL} if method == 'POST' else {}
    if payload is not None:
        headers['Content-Type'] = 'application/json'
        payload = json.dumps(payload)
    if cookie:
        headers['Cookie'] = cookie
    conn = http.client.HTTPSConnection('localhost', PORT, timeout=5, context=TLS)
    try:
        conn.request(method, path, body=payload, headers=headers)
        response = conn.getresponse()
        return response.status, response.read(), response.getheader('Set-Cookie')
    finally:
        conn.close()


def start():
    proc = subprocess.Popen([ENTRYPOINT, '--serve', '--no-browser'])
    try:
        for _ in range(60):
            check(proc.poll() is None, 'TaskDeck daemon exited during startup')
            try:
                if request('/api/health')[0] == 200:
                    return proc
            except OSError:
                pass
            time.sleep(0.25)
        raise RuntimeError('health probe timed out')
    except BaseException:
        stop(proc)
        raise


def stop(proc):
    proc.terminate()
    try:
        proc.wait(timeout=10)
    except subprocess.TimeoutExpired:
        proc.kill()
        proc.wait()


def check_auth(secret):
    check(request('/api/tasks')[0] == 401, 'anonymous task list must be denied')
    status, _, cookie = request('/api/auth/login', 'POST', {'username': 'smoke-admin', 'password': secret})
    check(status == 200 and cookie, 'Shared Server admin login failed')
    status, body, _ = request('/api/auth/me', cookie=cookie.split(';', 1)[0])
    principal = json.loads(body)
    check(status == 200 and principal.get('username') == 'smoke-admin', 'login did not yield the expected identity')
    check(principal.get('project_key') == 'deployment-smoke', 'login did not yield the expected project')


def main():
    check(os.getuid() == 1000, 'incorrect process UID')
    check(os.statvfs('/').f_flag & os.ST_RDONLY, 'rootfs not read-only')
    check(os.statvfs(INI).f_flag & os.ST_RDONLY, 'INI not on a read-only mount')
    check(not Path('/var/run/docker.sock').exists(), 'unexpected Docker socket')
    check(not Path('/data/projects').exists(), 'unexpected host projects directory')
    secret = secrets.token_urlsafe(36)
    subprocess.run([ENTRYPOINT, '--shared-admin-bootstrap', 'smoke-admin', '--shared-admin-password-stdin'],
                   input=secret + '\n', text=True, check=True, timeout=60)
    check(DB.is_file() and DB.stat().st_mode & 0o777 == 0o600, 'expected a private persistent identity DB')
    check((WORKSPACE / '.vscode/tasks.json').is_file(), 'workspace initialization failed')
    HISTORY.parent.mkdir()
    HISTORY.write_text('workspace write probe\n')
    for restart in (False, True):
        proc = start()
        try:
            check_auth(secret)
            check(HISTORY.read_text() == 'workspace write probe\n', 'workspace write probe disappeared')
            print(f'PASS: fixed HTTPS port {PORT}, admin login, anonymous API denial, workspace marker ({"restart" if restart else "first start"})', flush=True)
        finally:
            stop(proc)
    print('PASS: non-root, read-only image/config, persistent identity DB across daemon restart')


if __name__ == '__main__':
    main()
