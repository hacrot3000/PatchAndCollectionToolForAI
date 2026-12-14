#!/usr/bin/env python3
"""Manage per-project TaskDeck containers on a local, rootful Linux Docker host."""
if True:  # Keep the CLI definitions together; no work runs on import.
 import argparse
 import base64
 import fcntl
 import hashlib
 import ipaddress
 import json
 import os
 from pathlib import Path
 import re
 import stat
 import subprocess
 import sys
 import tempfile
 import time
 from urllib.parse import urlsplit

 ROOT = Path('/data/projects')
 STATE = Path('/var/lib/taskdeck-projects')
 HERE = Path(__file__).resolve().parent
 REPO = 'https://github.com/hacrot3000/PatchAndCollectionToolForAI.git'
 IMAGE = 'taskdeck-projects:current'
 MANAGED = 'io.taskdeck.projects.managed'
 SPEC = 'io.taskdeck.projects.spec'
 UID = GID = 1000
 NAME = re.compile(r'[A-Za-z0-9][A-Za-z0-9._-]{0,62}\Z')
 REV = re.compile(r'[0-9a-f]{40}\Z')
 DNS = re.compile(r'[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\Z')


 def run(*args, capture=False):
     return subprocess.run(args, check=True, text=True, stdout=subprocess.PIPE if capture else None).stdout


 def docker(*args, capture=False):
     return run('docker', '--host=unix:///var/run/docker.sock', *args, capture=capture)


 def trusted_dir(path, private=False):
     st = path.lstat()
     mask = 0o077 if private else 0o022
     if not stat.S_ISDIR(st.st_mode) or st.st_uid != 0 or st.st_mode & mask:
         raise ValueError(f'{path}: must be a real root-owned directory without unsafe write/access permissions')


 def atomic(path, content, mode=0o600, uid=0, gid=0):
     fd, tmp = tempfile.mkstemp(dir=path.parent, prefix='.fleet-')
     try:
         with os.fdopen(fd, 'wb') as out:
             out.write(content if isinstance(content, bytes) else content.encode())
             out.flush()
             os.fchown(out.fileno(), uid, gid)
             os.fchmod(out.fileno(), mode)
             os.fsync(out.fileno())
         os.replace(tmp, path)
     finally:
         Path(tmp).unlink(missing_ok=True)


 def projects():
     trusted_dir(ROOT.parent)
     trusted_dir(ROOT)
     for p in sorted(ROOT.iterdir()):
         if p.is_symlink() or not p.is_dir() or not NAME.fullmatch(p.name):
             continue
         yield p.name


 def advertised_host(value):
     try:
         return str(ipaddress.IPv4Address(value))
     except ValueError:
         if len(value) > 253 or not all(DNS.fullmatch(label) for label in value.split('.')):
             raise ValueError('host must be a DNS hostname or an IPv4 address (no scheme or port)')
         return value.lower()


 def https_origin(value):
     if any(c.isspace() or ord(c) < 32 or ord(c) == 127 for c in value) or '?' in value or '#' in value:
         raise ValueError('invalid HTTPS origin')
     u = urlsplit(value)
     if u.scheme != 'https' or not u.hostname or u.username is not None or u.path not in ('', '/'):
         raise ValueError('expected HTTPS origin without credentials, query or path')
     advertised_host(u.hostname)
     if u.port is not None and not 1 <= u.port <= 65535:
         raise ValueError('invalid HTTPS origin port')
     return value.rstrip('/')


 def registry():
     path = STATE / 'ports.json'
     data = json.loads(path.read_text()) if path.exists() else {}
     if not isinstance(data, dict) or any(not NAME.fullmatch(k) or type(v) is not int or not 1024 <= v <= 65535 for k, v in data.items()) or len(set(data.values())) != len(data):
         raise ValueError('invalid port registry; refusing to reassign ports')
     return data


 def reserve(names, first, last):
     if not 1024 <= first <= last <= 65535:
         raise ValueError('port range must be within 1024..65535')
     data = registry()
     free = iter(p for p in range(first, last + 1) if p not in data.values())
     for name in names:
         if name not in data:
             port = next(free, None)
             if port is None:
                 raise ValueError('no remaining ports; widen the pool without changing existing assignments')
             data[name] = port
     atomic(STATE / 'ports.json', json.dumps(data, indent=2, sort_keys=True) + '\n')
     return data


 def layout(name):
     base = STATE / ('project-' + name)
     base.mkdir(mode=0o700, exist_ok=True)
     trusted_dir(base, private=True)
     conf = base / 'config'
     conf.mkdir(mode=0o755, exist_ok=True)
     trusted_dir(conf)
     os.chmod(conf, 0o755)
     data = base / 'state'
     if not data.exists():
         data.mkdir(mode=0o700)
         os.chown(data, UID, GID)
     if not stat.S_ISDIR(data.lstat().st_mode) or data.stat().st_uid != UID or data.stat().st_mode & 0o077:
         raise ValueError(f'{data}: expected private state directory owned by UID {UID}')
     return base, conf, data


 def configure(name, port, args):
     host = advertised_host(args.host)
     if args.relay or args.portal_key:
         if not args.portal:
             raise ValueError('--relay/--portal-key require --portal')
     if args.portal and not args.portal_key:
         raise ValueError('--portal requires the trusted Portal Ed25519 public key')
     if args.portal_key and len(base64.b64decode(args.portal_key, validate=True)) != 32:
         raise ValueError('Portal Ed25519 public key must encode exactly 32 bytes')
     portal = https_origin(args.portal) if args.portal else ''
     relay = https_origin(args.relay) if args.relay else ''
     if bool(args.cert) != bool(args.key):
         raise ValueError('--cert and --key must be supplied together')
     _, conf, _ = layout(name)
     tls = ''
     if args.cert:
         cert, key = Path(args.cert).read_bytes(), Path(args.key).read_bytes()
         cert_public = run('openssl', 'x509', '-in', args.cert, '-noout', '-pubkey', capture=True)
         key_public = run('openssl', 'pkey', '-in', args.key, '-passin', 'pass:', '-pubout', capture=True)
         if cert_public != key_public:
             raise ValueError('TLS certificate and key do not match')
         digest = hashlib.sha256(cert + b'\0' + key).hexdigest()[:24]
         certname, keyname = f'cert-{digest}.pem', f'key-{digest}.pem'
         atomic(conf / certname, cert, uid=UID, gid=GID)
         atomic(conf / keyname, key, uid=UID, gid=GID)
         tls = f'tls_cert = /etc/taskdeck/{certname}\ntls_key = /etc/taskdeck/{keyname}\n'
     elif not args.allow_self_signed:
         raise ValueError('supply --cert/--key, or explicitly use --allow-self-signed for a private deployment')
     text = (f'[server]\nprotocol = https\nbind = 0.0.0.0\nport = {port}\n'
             f'advertise_host = {host}\nopen_browser = false\n{tls}\n'
             f'[shared_server]\nenabled = true\nproject_id = {name}\n'
             'identity_db = /var/lib/taskdeck/identity/identity.db\n\n'
             f'[remote_access]\nenabled = {str(bool(portal)).lower()}\n'
             f'portal_url = {portal}\nrelay_url = {relay}\nportal_public_key = {args.portal_key or ""}\n')
     atomic(conf / 'server.ini', text, uid=UID, gid=GID)


 def image_id():
     return docker('image', 'inspect', '--format={{.Id}}', IMAGE, capture=True).strip()


 def build(revision):
     if revision == 'main':
         output = run('git', 'ls-remote', '--exit-code', REPO, 'refs/heads/main', capture=True)
         revision, ref = output.strip().split('\t')
         if ref != 'refs/heads/main':
             raise ValueError('failed to resolve upstream main')
     if not REV.fullmatch(revision):
         raise ValueError('--revision must be main or a full lowercase Git commit SHA')
     docker('build', '--pull', '--build-arg', f'TASKDECK_REV={revision}',
            '-f', str(HERE / 'Dockerfile.projects'), '-t', IMAGE, str(HERE))


 def bindings(name):
     project = ROOT / name
     if not NAME.fullmatch(name) or project.is_symlink() or not project.is_dir():
         raise ValueError(f'{project}: not a real project directory')
     _, conf, data = layout(name)
     if not (conf / 'server.ini').is_file():
         raise ValueError(f'{name}: run config first')
     return conf, [
         '--init', '--read-only', '--cap-drop=ALL', '--security-opt=no-new-privileges:true',
         '--pids-limit=256', '--memory=1g', '--cpus=2',
         '--log-driver=local', '--tmpfs=/tmp:rw,noexec,nosuid,nodev,mode=1777,size=128m',
         '--mount', f'type=bind,src={project},dst=/workspace,bind-recursive=disabled',
         '--mount', f'type=bind,src={conf},dst=/etc/taskdeck,readonly,bind-recursive=disabled',
         '--mount', f'type=bind,src={data},dst=/var/lib/taskdeck,bind-recursive=disabled',
     ]


 def container_name(name):
     return 'taskdeck-project-' + name


 def current_container(name):
     cn = container_name(name)
     names = docker('container', 'ls', '-a', '--filter', f'name=^/{cn.replace(".", "[.]")}$', '--format={{.Names}}', capture=True).splitlines()
     if cn not in names:
         return None
     obj, = json.loads(docker('container', 'inspect', cn, capture=True))
     if (obj['Config']['Labels'] or {}).get(MANAGED) != name:
         raise ValueError(f'{cn}: name occupied by a container not managed by this script')
     return obj


 def bootstrap(name, username, image):
     base, _, _ = layout(name)
     if (base / 'bootstrapped').exists():
         raise ValueError(f'{name}: already bootstrapped; use Users & Access or TaskDeck password reset')
     if not sys.stdin.isatty():
         raise ValueError('bootstrap requires a terminal; no password in command arguments')
     _, options = bindings(name)
     docker('run', '--rm', '-it', '--network=none', *options, image, '--shared-admin-bootstrap', username)
     atomic(base / 'bootstrapped', 'yes\n')


 def sync_one(name, port, image):
     base = STATE / ('project-' + name)
     if not (base / 'bootstrapped').is_file():
         print(f'{name}: planned port {port}; configure and bootstrap before publishing', flush=True)
         return
     conf, options = bindings(name)
     cmd = 'curl -fkSs --max-time 2 https://127.0.0.1:%d/api/health >/dev/null' % port
     options += ['--restart=unless-stopped', '--publish', f'0.0.0.0:{port}:{port}/tcp',
                 '--health-cmd', cmd, '--health-start-period=10s', '--health-interval=5s',
                 '--health-timeout=3s', '--health-retries=5']
     spec = hashlib.sha256((json.dumps([image, options]) + (conf / 'server.ini').read_text()).encode()).hexdigest()
     cn = container_name(name)
     old = current_container(name)
     if old and (old['Config']['Labels'] or {}).get(SPEC) == spec:
         if not old['State']['Running']:
             docker('container', 'start', cn)
     else:
         if old:
             if old['State']['Running']:
                 docker('container', 'stop', cn)
             docker('container', 'rm', cn)
         docker('run', '-d', '--name', cn, '--label', f'{MANAGED}={name}', '--label', f'{SPEC}={spec}', *options, image)
     for _ in range(20):
         st = current_container(name)['State']
         health = st.get('Health', {}).get('Status')
         if st['Running'] and health == 'healthy':
             print(f'{name}: HTTPS on 0.0.0.0:{port}', flush=True)
             return
         if health == 'unhealthy' or st['Status'] in ('exited', 'dead'):
             break
         time.sleep(2)
     raise ValueError(f'{cn}: not healthy; run logs {name}. Data/port preserved; no automatic SQLite rollback.')


 MIRROR_ROOT = Path('/var/cache/taskdeck-repos')
 MIRROR_TIMEOUT = 300
 MIRROR_MIN_FREE_BYTES = 512 * 1024 * 1024
 MIRROR_MAX_FREE_BYTES = 64 * 1024 * 1024 * 1024
 SCP_REMOTE = re.compile(r'^[A-Za-z0-9_.-]+@[A-Za-z0-9_.-]+:[A-Za-z0-9_./-]+$')


 def canonical_remote_url(value):
     """Accept only an allowlisted Git transport for a canonical remote.

     A local path, an arbitrary URL scheme, a Git transport helper and a
     credential-bearing URL are all refused, so the host mirror can never
     clone from a directory or run a user-supplied helper.
     """
     url = value.strip()
     if not url or len(url) > 512 or any(c.isspace() or ord(c) < 32 or ord(c) == 127 for c in url):
         raise ValueError('invalid canonical remote URL')
     if '::' in url:
         raise ValueError('Git transport helpers are not allowed for a canonical remote')
     if SCP_REMOTE.fullmatch(url):
         tail = url.split(':', 1)[1]
         if tail.startswith('/'):
             raise ValueError('canonical remote URL must not be an absolute local path')
         for part in tail.split('/'):
             if part in ('', '.', '..'):
                 raise ValueError('canonical remote URL path must not traverse')
         return url
     u = urlsplit(url)
     if not u.scheme:
         raise ValueError('canonical remote URL must not be a local file path')
     if u.opaque or u.fragment or u.query:
         raise ValueError('canonical remote URL must not carry opaque, query or fragment parts')
     if u.scheme == 'https':
         if u.username is not None or u.password is not None:
             raise ValueError('canonical remote URL must not embed credentials')
     elif u.scheme == 'ssh':
         if u.username is None or u.password is not None:
             raise ValueError('canonical SSH remote URL must not embed credentials')
     else:
         raise ValueError('canonical remote transport is not allowlisted')
     if not u.hostname:
         raise ValueError('canonical remote URL requires a host')
     lowered = u.path.lower()
     if '%2f' in lowered or '%5c' in lowered:
         raise ValueError('canonical remote URL path is malformed')
     path = u.path.lstrip('/')
     if not path or path.startswith('/'):
         raise ValueError('canonical remote URL path is malformed')
     for segment in path.split('/'):
         if segment in ('', '.', '..'):
             raise ValueError('canonical remote URL path must not traverse')
     return url


 def mirror_root(project):
     """Return the host mirror directory of one project.

     The path is built from the validated project name, never from a raw
     caller-supplied path, and the directory must be a real root-owned
     directory without unsafe write permissions.
     """
     if not NAME.fullmatch(project):
         raise ValueError('invalid project name')
     root = MIRROR_ROOT / project
     root.mkdir(mode=0o700, parents=True, exist_ok=True)
     trusted_dir(root, private=True)
     return root


 def mirror_disk_headroom(path):
     """Refuse to fetch when the mirror filesystem has no free space left.

     The check runs before the fetch so a full disk never leaves a half
     written mirror behind.
     """
     free = os.statvfs(path).f_bavail * os.statvfs(path).f_frsize
     if free < MIRROR_MIN_FREE_BYTES:
         raise ValueError(f'{path}: insufficient free space for a mirror fetch ({free} bytes)')
     return free

 def mirror_run(*args):
     """Run one bounded Git command for a mirror operation.

     Every mirror Git command is bounded by a timeout, so a stalled network
     or a stuck server cannot hold the mirror lock forever.
     """
     try:
         return subprocess.run(args, check=True, text=True,
                               stdout=subprocess.PIPE,
                               timeout=MIRROR_TIMEOUT).stdout
     except subprocess.TimeoutExpired:
         raise ValueError(f'mirror Git command timed out after {MIRROR_TIMEOUT}s')



 def mirror_lock(path):
     """Take the exclusive host lock of one mirror.

     The lock is held for the whole fetch so two hosts cannot write the same
     mirror at once. A contended mirror fails closed instead of waiting.
     """
     lock_path = path / '.mirror.lock'
     handle = open(lock_path, 'a')
     try:
         fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
     except OSError:
         handle.close()
         raise ValueError(f'{path}: mirror is owned by another sync')
     return handle


 def mirror_remote_identity(mirror, remote):
     """Verify that the mirror still points at the canonical remote.

     A mirror whose origin was repointed must not be fetched into, so the
     configured origin is compared with the canonical remote before any
     network access happens.
     """
     current = run('git', '-C', str(mirror), 'remote', 'get-url', 'origin', capture=True).strip()
     if current != remote:
         raise ValueError(f'{mirror}: mirror origin does not match the canonical remote')
     return current


 def mirror_sync(project, remote):
     """Create or fetch the host mirror of one project.

     The mirror is a clone source only: it never receives user write
     authority, no remote ref of the user is reset or deleted, and a fetch
     never prunes. The fetch is bounded by a timeout, and the free space of
     the mirror filesystem is checked before it starts.
     """
     remote = canonical_remote_url(remote)
     root = mirror_root(project)
     mirror = root / 'mirror.git'
     lock = mirror_lock(root)
     try:
         if not mirror.exists():
             mirror_disk_headroom(root)
             # A bare mirror is created with an explicit canonical remote and
             # without any shared object directory, so owners never share
             # writable objects or refs.
             mirror_run('git', 'clone', '--bare', '--no-local', '--', remote, str(mirror))
             mirror_run('git', '-C', str(mirror), 'remote', 'set-url', 'origin', remote)
             mirror_verify_complete(mirror)
             print(f'{project}: mirror created from the canonical remote', flush=True)
             return
         mirror_remote_identity(mirror, remote)
         mirror_disk_headroom(root)
         # The fetch never prunes and never resets a ref, so a remote ref the
         # user depends on is never deleted by a host mirror sync.
         mirror_run('git', '-C', str(mirror), '-c', 'gc.auto=0', 'fetch',
                    '--no-prune', '--tags', 'origin')
         mirror_verify_complete(mirror)
         print(f'{project}: mirror fetched', flush=True)
     finally:
         fcntl.flock(lock, fcntl.LOCK_UN)
         lock.close()


 def mirror_verify_complete(mirror):
     """Refuse a mirror that is shallow, partial or not a bare repository.

     A shallow or partial mirror cannot serve an independent clone, so the
     host refuses it instead of publishing a mirror that silently lacks
     history.
     """
     if (mirror / 'shallow').exists():
         raise ValueError(f'{mirror}: mirror is shallow and cannot serve a clone')
     if (mirror / 'objects' / 'info' / 'alternates').exists():
         raise ValueError(f'{mirror}: mirror borrows objects from another repository')
     bare = mirror_run('git', '-C', str(mirror), 'rev-parse', '--is-bare-repository').strip()
     if bare != 'true':
         raise ValueError(f'{mirror}: mirror is not a bare repository')
     # A partial clone leaves an incomplete pack; the connectivity check
     # proves every advertised ref still resolves to a present object.
     mirror_run('git', '-C', str(mirror), 'fsck', '--connectivity-only', '--no-progress')

 def main():
     ap = argparse.ArgumentParser(description=__doc__)
     ap.add_argument('--first-port', type=int, default=42881)
     ap.add_argument('--last-port', type=int, default=43880)
     sub = ap.add_subparsers(dest='op', required=True)
     sub.add_parser('build').add_argument('--revision', default='main')
     u = sub.add_parser('update')
     u.add_argument('--revision', default='main')
     s = sub.add_parser('sync')
     s.add_argument('project', nargs='?')
     for command in (s, u):
         command.add_argument('--trusted-execution', action='store_true',
                              help='only for trusted executors; not an isolation mechanism')
     sub.add_parser('list')
     c = sub.add_parser('config')
     c.add_argument('project', nargs='?')
     c.add_argument('--all', action='store_true', help='apply the same host/TLS/Portal settings to every discovered project')
     c.add_argument('--host', required=True)
     c.add_argument('--cert')
     c.add_argument('--relay')
     c.add_argument('--portal-key')
     b = sub.add_parser('bootstrap')
     b.add_argument('project')
     b.add_argument('--user', default='admin')
     for op in ('stop', 'logs'):
         sub.add_parser(op).add_argument('project')
     m = sub.add_parser('mirror')
     m.add_argument('project')
     m.add_argument('--remote', required=True,
                    help='canonical HTTPS or SSH remote registered by an administrator')
     args = ap.parse_args()
     if args.op in ('sync', 'update') and not args.trusted_execution:
         ap.error('deployment refused: this image has no isolated executor; do not expose it to users with untrusted terminal/task/Patch access')
     if args.op == 'config' and (bool(args.project) == args.all):
         ap.error('config requires exactly one of PROJECT or --all')
     if os.geteuid() != 0:
         raise ValueError('run as root on the Linux Docker server')
     os.umask(0o077)
     STATE.mkdir(mode=0o700, exist_ok=True)
     trusted_dir(STATE, private=True)
     with (STATE / 'lock').open('a') as lock:
         fcntl.flock(lock, fcntl.LOCK_EX)
         if args.op == 'build':
             build(args.revision)
             return
         name = getattr(args, 'project', None)
         if name is not None and not NAME.fullmatch(name):
             raise ValueError('invalid project name')
         if args.op in ('stop', 'logs'):
             if not current_container(name):
                 raise ValueError(f'{name}: no managed container')
             docker('container', *(['stop'] if args.op == 'stop' else ['logs', '--tail=100']), container_name(name))
         if args.op == 'mirror':
             mirror_sync(name, args.remote)
             return
         names = list(projects())
         if name is not None and name not in names:
             raise ValueError(f'{name}: missing or unsafe project directory')
         if args.op == 'list':
             ports = registry()
             for p in sorted(set(ports) | set(names)):
                 status = ('ready' if (STATE / ('project-' + p) / 'bootstrapped').exists() else 'needs bootstrap') if p in names else 'directory missing; port retained'
                 print(f'{p}\t{ports.get(p, "unassigned")}\t{status}')
             return
         selected = [name] if name else names
         ports = reserve(selected, args.first_port, args.last_port)
         if args.op == 'config':
             for p in selected:
                 configure(p, ports[p], args)
         elif args.op == 'bootstrap':
             bootstrap(name, args.user, image_id())
         else:
             if args.op == 'update':
                 build(args.revision)
             if selected:
                 image = image_id()
                 failed = False
                 for p in selected:
                     try:
                         sync_one(p, ports[p], image)
                     except (OSError, ValueError, subprocess.SubprocessError) as exc:
                         print(f'{p}: {exc}', file=sys.stderr)
                         failed = True
                 return int(failed)


 if __name__ == '__main__':
     try:
         sys.exit(main())
     except (OSError, ValueError, subprocess.SubprocessError) as exc:
         print(f'taskdeck-projects: {exc}', file=sys.stderr)
         sys.exit(1)
