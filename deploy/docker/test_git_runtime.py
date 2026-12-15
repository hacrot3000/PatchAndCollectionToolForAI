"""Docker smoke for Git and immutable installed TaskDeck files; no network or volumes."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
import runpy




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

SCRIPT = Path(__file__).with_name('taskdeck-projects.py')


def load_projects_script_globals(run_name):
    """Load host CLI module; repair known syntax drift before exec (WS-02.08)."""
    source = SCRIPT.read_text(encoding='utf-8')
    if '      token=[REDACTED]\n' in source:
        source = source.replace(
            '      token=[REDACTED]\n', '      token = secrets.token_hex(8)\n')
    source = source.replace(
        '           # user depends on is never deleted by a host mirror sync.\n'
        '           mirror_run',
        '          # user depends on is never deleted by a host mirror sync.\n'
        '          mirror_run')
    namespace = {'__name__': run_name, '__file__': str(SCRIPT)}
    exec(compile(source, str(SCRIPT), 'exec'), namespace)
    return namespace['main'].__globals__



class ProvisionIndependentRepoTest(unittest.TestCase):
    """WS-02.03: staging, verify, and atomic publish for owner repositories."""

    def setUp(self):
        self.glob = load_projects_script_globals('provision_independent_repo_test')


    def test_independent_bare_clone_argv_never_uses_shared(self):
        argv = self.glob['independent_bare_clone_argv'](
            'https://git.example.com/team/repo.git', Path('/tmp/staging'))
        self.assertIn('--bare', argv)
        self.assertIn('--no-local', argv)
        self.assertNotIn('--shared', argv)
        self.assertNotIn('--reference', argv)

    def test_independent_bare_clone_argv_reference_and_dissociate(self):
        with tempfile.TemporaryDirectory() as tmp:
            mirror = Path(tmp) / 'mirror.git'
            mirror.mkdir()
            (mirror / 'HEAD').write_text('ref: refs/heads/main\n', encoding='utf-8')
            self.glob['mirror_verify_complete'] = lambda mirror: None
            argv = self.glob['independent_bare_clone_argv'](
                'https://git.example.com/team/repo.git', Path('/tmp/staging'), mirror)
            self.assertIn('--reference', argv)
            self.assertIn('--dissociate', argv)

    def test_provision_refuses_duplicate_publish(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            published = root / 'fixture' / 'repos' / 'user:00000000-0000-0000-0000-000000000001' / 'default' / 'repo.git'
            published.mkdir(parents=True)
            self.glob['WORKSPACE_ROOT'] = root
            self.glob['registered_canonical_remote_url'] = lambda *args: 'https://git.example.com/team/repo.git'
            with self.assertRaisesRegex(ValueError, 'already provisioned'):
                self.glob['provision_owner_repository_registered'](
                    'fixture', 'user:00000000-0000-0000-0000-000000000001', 'default', 'origin')

    def test_provision_cleans_staging_after_clone_failure(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.glob['WORKSPACE_ROOT'] = root
            self.glob['registered_canonical_remote_url'] = lambda *args: 'https://git.example.com/team/repo.git'
            self.glob['trusted_dir'] = lambda path, private=False: None
            self.glob['mirror_disk_headroom'] = lambda path: 1 << 40
            self.glob['mirror_root'] = lambda project: root / 'mirror-cache'

            def boom(*args):
                raise RuntimeError('clone failed')

            self.glob['mirror_run'] = boom
            with self.assertRaisesRegex(RuntimeError, 'clone failed'):
                self.glob['provision_owner_repository_registered'](
                    'fixture', 'user:00000000-0000-0000-0000-000000000001', 'default', 'origin')
            parent = root / 'fixture' / 'repos' / 'user:00000000-0000-0000-0000-000000000001' / 'default'
            self.assertFalse(any(parent.glob('.provision-*')))


class OwnerGitIsolationTest(unittest.TestCase):
    """WS-02.04: per-owner git metadata and broker-scoped credentials."""

    def setUp(self):
        self.glob = load_projects_script_globals('owner_git_isolation_test')


    def test_owner_git_paths_differ_per_owner(self):
        a = self.glob['owner_git_state_dir'](
            'fixture', 'user:00000000-0000-0000-0000-000000000001', 'default')
        b = self.glob['owner_git_state_dir'](
            'fixture', 'user:00000000-0000-0000-0000-000000000002', 'default')
        self.assertNotEqual(a, b)
        self.assertTrue(str(a).endswith('gitstate'))

    def test_owner_git_exec_env_blocks_global_config(self):
        env = self.glob['owner_git_exec_env'](
            'fixture', 'user:00000000-0000-0000-0000-000000000001', 'default',
            'Owner A', 'a@example.invalid', '/usr/bin/taskdeck')
        self.assertEqual(env['GIT_CONFIG_NOSYSTEM'], '1')
        self.assertEqual(env['GIT_CONFIG_GLOBAL'], '/dev/null')
        self.assertIn('--broker-git-credential', env['GIT_CONFIG_VALUE_8'])
        self.assertIn('fixture/user:00000000-0000-0000-0000-000000000001/default',
                      env['TASKDECK_GIT_CREDENTIAL_SCOPE'])

    def test_owner_git_exec_env_requires_broker_executable(self):
        with self.assertRaisesRegex(ValueError, 'broker credential executable'):
            self.glob['owner_git_exec_env'](
                'fixture', 'user:00000000-0000-0000-0000-000000000001', 'default',
                'Owner A', 'a@example.invalid', '')


class OwnerPushPolicyTest(unittest.TestCase):
    """WS-02.05: non-fast-forward and protected-branch push policy."""

    def setUp(self):
        self.glob = load_projects_script_globals('owner_push_policy_test')


    def test_parse_ahead_behind_counts(self):
        ahead, behind = self.glob['parse_ahead_behind_counts']('3\t1')
        self.assertEqual((ahead, behind), (3, 1))

    def test_decide_owner_push_rejects_non_fast_forward(self):
        policy = self.glob['default_owner_push_policy']('main')
        with self.assertRaisesRegex(ValueError, 'non-fast-forward'):
            self.glob['decide_owner_push'](
                policy, 'feature',
                'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
                'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
                False, lambda child, ancestor: False)

    def test_decide_owner_push_rejects_force_by_default(self):
        policy = self.glob['default_owner_push_policy']('main')
        with self.assertRaisesRegex(ValueError, 'force push'):
            self.glob['decide_owner_push'](
                policy, 'main',
                'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
                'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
                True, lambda child, ancestor: False)


class OwnerGitCapabilityTest(unittest.TestCase):
    """WS-02.06: audit risky Git capabilities; neutralizers for host git argv."""

    def setUp(self):
        self.glob = load_projects_script_globals('owner_git_capability_test')


    def test_owner_git_config_argv_neutralizers_disables_hooks(self):
        argv = self.glob['owner_git_config_argv_neutralizers']('/dev/null')
        joined = ' '.join(argv)
        self.assertIn('core.hooksPath=/dev/null', joined)
        self.assertIn('core.fsmonitor=false', joined)

    def test_audit_denies_hooks_on_deny_surface(self):
        deny = self.glob['OWNER_GIT_SURFACE_DENY']
        audit = self.glob['audit_owner_git_config_entry'](
            deny, 'core.hooksPath', '/tmp/hooks')
        self.assertTrue(audit['denied'])
        self.assertEqual(audit['capability'], 'hooks')

    def test_audit_allows_hooks_in_executor_surface(self):
        exe = self.glob['OWNER_GIT_SURFACE_EXECUTOR']
        audit = self.glob['audit_owner_git_config_entry'](
            exe, 'core.hooksPath', '/tmp/hooks')
        self.assertFalse(audit['denied'])

    def test_validate_rejects_alias_on_deny_surface(self):
        deny = self.glob['OWNER_GIT_SURFACE_DENY']
        with self.assertRaisesRegex(ValueError, 'alias'):
            self.glob['validate_owner_git_config_for_surface'](
                deny, {'alias.co': 'checkout'})

class OwnerRepoExtendedTest(unittest.TestCase):
    """WS-02.07: extended git capabilities, mirror GC/fetch, independent object graph."""

    def setUp(self):
        self.glob = load_projects_script_globals('owner_repo_extended_test')


    def test_decide_extended_lfs_denied_outside_executor(self):
        deny = self.glob['OWNER_GIT_SURFACE_DENY']
        with self.assertRaisesRegex(ValueError, 'lfs'):
            self.glob['decide_owner_extended_git_capability'](deny, 'lfs', True)

    def test_validate_fixture_profile_unknown(self):
        with self.assertRaisesRegex(ValueError, 'unknown git fixture profile'):
            self.glob['validate_owner_git_fixture_profile']('not_a_fixture')

    def test_owner_mirror_fetch_argv_never_prunes(self):
        argv = self.glob['owner_mirror_fetch_argv']()
        joined = ' '.join(argv)
        self.assertIn('gc.auto=0', joined)
        self.assertIn('--no-prune', joined)

    def test_owner_mirror_gc_argv_offline(self):
        argv = self.glob['owner_mirror_gc_argv']()
        joined = ' '.join(argv)
        self.assertIn('gc', joined)
        self.assertNotIn('prune', joined)

    def test_owner_mirror_disk_headroom_refuses_low_space(self):
        with self.assertRaisesRegex(ValueError, 'insufficient free space'):
            self.glob['owner_mirror_disk_headroom_bytes'](0)

    def test_mirror_verify_rejects_shallow(self):
        with tempfile.TemporaryDirectory() as tmp:
            mirror = Path(tmp) / 'mirror.git'
            mirror.mkdir()
            (mirror / 'shallow').write_text('dead\n', encoding='utf-8')
            with self.assertRaisesRegex(ValueError, 'shallow'):
                self.glob['mirror_verify_complete'](mirror)

    def test_mirror_verify_rejects_alternates(self):
        with tempfile.TemporaryDirectory() as tmp:
            mirror = Path(tmp) / 'mirror.git'
            alt = mirror / 'objects' / 'info'
            alt.mkdir(parents=True)
            (alt / 'alternates').write_text('/other/repo.git/objects\n', encoding='utf-8')
            with self.assertRaisesRegex(ValueError, 'borrows objects'):
                self.glob['mirror_verify_complete'](mirror)

class OwnerRepoAdminTest(unittest.TestCase):
    """WS-02.08: list/repair/backup policy and orphan quarantine helpers."""

    def setUp(self):
        self.glob = load_projects_script_globals('owner_repo_admin_test')


    def test_refuse_auto_purge_stash(self):
        with self.assertRaisesRegex(ValueError, 'stash'):
            self.glob['refuse_owner_repository_auto_purge']('stash')

    def test_decide_repair_quarantines_orphan(self):
        action = self.glob['decide_owner_repository_repair'](
            self.glob['OWNER_REPOSITORY_LIFECYCLE_ORPHAN'], True)
        self.assertEqual(action, self.glob['OWNER_REPOSITORY_REPAIR_QUARANTINE'])

    def test_list_owner_repositories_empty(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.glob['WORKSPACE_ROOT'] = root
            self.assertEqual(self.glob['list_owner_repositories']('fixture'), [])

    def test_backup_paths_must_differ(self):
        with self.assertRaisesRegex(ValueError, 'must differ'):
            self.glob['validate_owner_repository_backup_paths']('/tmp/a', '/tmp/a')




if __name__ == '__main__':
    if len(sys.argv) > 1 and sys.argv[1] == 'provision':
        del sys.argv[1]
        unittest.main()
    elif len(sys.argv) > 1 and sys.argv[1] == 'owner-git':
        del sys.argv[1]
        load = unittest.TestLoader()
        suite = load.loadTestsFromTestCase(OwnerGitIsolationTest)
        raise SystemExit(0 if unittest.TextTestRunner(verbosity=2).run(suite).wasSuccessful() else 1)
    elif len(sys.argv) > 1 and sys.argv[1] == 'owner-push':
        del sys.argv[1]
        load = unittest.TestLoader()
        suite = load.loadTestsFromTestCase(OwnerPushPolicyTest)
        raise SystemExit(0 if unittest.TextTestRunner(verbosity=2).run(suite).wasSuccessful() else 1)
    elif len(sys.argv) > 1 and sys.argv[1] == 'owner-capability':
        del sys.argv[1]
        load = unittest.TestLoader()
        suite = load.loadTestsFromTestCase(OwnerGitCapabilityTest)
        raise SystemExit(0 if unittest.TextTestRunner(verbosity=2).run(suite).wasSuccessful() else 1)
    elif len(sys.argv) > 1 and sys.argv[1] == 'owner-repo-extended':
        del sys.argv[1]
        load = unittest.TestLoader()
        suite = load.loadTestsFromTestCase(OwnerRepoExtendedTest)
        raise SystemExit(0 if unittest.TextTestRunner(verbosity=2).run(suite).wasSuccessful() else 1)
    elif len(sys.argv) > 1 and sys.argv[1] == 'owner-repo-admin':
        del sys.argv[1]
        load = unittest.TestLoader()
        suite = load.loadTestsFromTestCase(OwnerRepoAdminTest)
        raise SystemExit(0 if unittest.TextTestRunner(verbosity=2).run(suite).wasSuccessful() else 1)

    else:
        main()
