"""Regression tests for the untrusted-executor deployment gate."""
import contextlib
import io
from pathlib import Path
import runpy
import sys
import unittest
from unittest import mock


SCRIPT = Path(__file__).with_name('taskdeck-projects.py')


class DeploymentGateTest(unittest.TestCase):
    def test_untrusted_sync_and_update_fail_before_host_access(self):
        # run_path loads definitions without invoking the CLI entry point.
        module = runpy.run_path(str(SCRIPT), run_name='executor_gate_test')
        for args in (['sync'], ['sync', 'demo'], ['update'], ['update', '--revision', 'main']):
            with self.subTest(args=args), mock.patch.object(sys, 'argv', [str(SCRIPT), *args]), \
                 mock.patch('os.geteuid', side_effect=AssertionError('host access before gate')), \
                 mock.patch('subprocess.run', side_effect=AssertionError('process launched before gate')), \
                 contextlib.redirect_stderr(io.StringIO()) as error:
                with self.assertRaises(SystemExit) as stopped:
                    module['main']()
                self.assertEqual(stopped.exception.code, 2)
                self.assertIn('deployment refused: this image has no isolated executor', error.getvalue())

    def test_host_build_does_not_require_trusted_execution_or_sync(self):
        module = runpy.run_path(str(SCRIPT), run_name='executor_gate_test')
        calls = []
        # Use an isolated state directory; never call Docker or inspect projects.
        import tempfile
        with tempfile.TemporaryDirectory() as tmp:
            module['main'].__globals__['STATE'] = Path(tmp)
            module['main'].__globals__['build'] = lambda revision: calls.append(revision)
            module['main'].__globals__['projects'] = lambda: self.fail('build scanned projects')
            module['main'].__globals__['trusted_dir'] = lambda path, private=False: None
            with mock.patch.object(sys, 'argv', [str(SCRIPT), 'build', '--revision', 'main']), \
                 mock.patch('os.geteuid', return_value=0), \
                 mock.patch.object(module['main'].__globals__['fcntl'], 'flock'):
                module['main']()
        self.assertEqual(calls, ['main'])

    def test_update_build_failure_never_replaces_containers(self):
        import tempfile
        module = runpy.run_path(str(SCRIPT), run_name='executor_gate_test')
        glob = module['main'].__globals__
        with tempfile.TemporaryDirectory() as tmp:
            glob['STATE'] = Path(tmp)
            glob['trusted_dir'] = lambda path, private=False: None
            glob['projects'] = lambda: iter(['fixture'])
            glob['reserve'] = lambda names, first, last: {'fixture': 42881}
            glob['image_id'] = lambda: self.fail('inspected image after failed build')
            glob['sync_one'] = lambda *args: self.fail('replaced container after failed build')
            def failed_build(revision):
                raise RuntimeError('fixture build failed')
            glob['build'] = failed_build
            with mock.patch.object(sys, 'argv', [str(SCRIPT), 'update', '--revision', 'main', '--trusted-execution']), \
                 mock.patch('os.geteuid', return_value=0), \
                 mock.patch.object(glob['fcntl'], 'flock'):
                with self.assertRaisesRegex(RuntimeError, 'fixture build failed'):
                with self.assertRaisesRegex(RuntimeError, 'fixture build failed'):
                    module['main']()


class MirrorManagerTest(unittest.TestCase):
    """The host mirror manager refuses unsafe remotes and unsafe mirrors."""

    def setUp(self):
        module = runpy.run_path(str(SCRIPT), run_name='mirror_manager_test')
        self.glob = module['main'].__globals__

    def test_canonical_remote_rejects_unsafe_transports(self):
        allowed = self.glob['canonical_remote_url']
        for value in ('https://git.example.com/team/repo.git',
                      'ssh://git@git.example.com/team/repo.git',
                      'git@git.example.com:team/repo.git'):
            self.assertEqual(allowed(value), value)
        for value in ('', '/var/lib/repos/remote.git', './relative.git',
                      'file:///var/lib/repos/remote.git',
                      'git://git.example.com/team/repo.git',
                      'ftp://git.example.com/team/repo.git',
                      'ext::sh -c "touch /tmp/pwn"', 'helper::whatever',
                      'https://user:secret@git.example.com/team/repo.git',
                      'ssh://user:secret@git.example.com/team/repo.git',
                      'https://git.example.com',
                      'https://git.example.com/team/../repo.git',
                      'https://git.example.com/team/repo.git?token=secret',
                      'https://git.example.com/team/repo.git#fragment'):
            with self.subTest(value=value):
                with self.assertRaises(ValueError):
                    allowed(value)

    def test_mirror_fetch_never_prunes_or_resets_a_ref(self):
        # The fetch argv must not prune, and the clone must not share objects
        # with another repository.
        module = runpy.run_path(str(SCRIPT), run_name='mirror_manager_test')
        glob = module['main'].__globals__
        recorded = []

        def fake_run(*args, capture=False):
            recorded.append(list(args))
            if 'fetch' in args:
                return ''
            if 'rev-parse' in args:
                return 'true'
            return ''

        glob['run'] = fake_run
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'mirror.git'
            root.mkdir()
            glob['mirror_root'] = lambda project: Path(tmp)
            glob['mirror_lock'] = lambda path: open(Path(tmp) / '.lock', 'a')
            glob['mirror_disk_headroom'] = lambda path: 1 << 40
            glob['mirror_verify_complete'] = lambda mirror: None
            glob['mirror_remote_identity'] = lambda mirror, remote: remote
            glob['mirror_sync']('fixture', 'https://git.example.com/team/repo.git')
        fetch = [args for args in recorded if 'fetch' in args]
        self.assertEqual(len(fetch), 1)
        argv = fetch[0]
        self.assertIn('--no-prune', argv)
        self.assertNotIn('--prune', argv)
        self.assertNotIn('--prune-tags', argv)
        for forbidden in ('--prune', 'reset', 'push', 'update'):
            self.assertNotIn(forbidden, argv)

    def test_mirror_clone_never_shares_objects(self):
        module = runpy.run_path(str(SCRIPT), run_name='mirror_manager_test')
        glob = module['main'].__globals__
        recorded = []

        def fake_run(*args, capture=False):
            recorded.append(list(args))
            if 'rev-parse' in args:
                return 'true'
            return ''

        glob['run'] = fake_run
        with tempfile.TemporaryDirectory() as tmp:
            glob['mirror_root'] = lambda project: Path(tmp)
            glob['mirror_lock'] = lambda path: open(Path(tmp) / '.lock', 'a')
            glob['mirror_disk_headroom'] = lambda path: 1 << 40
            glob['mirror_verify_complete'] = lambda mirror: None
            glob['mirror_sync']('fixture', 'https://git.example.com/team/repo.git')
        clone = [args for args in recorded if 'clone' in args]
        self.assertEqual(len(clone), 1)
        argv = clone[0]
        self.assertIn('--bare', argv)
        self.assertIn('--no-local', argv)
        self.assertNotIn('--shared', argv)

    def test_mirror_refuses_a_repointed_origin(self):
        module = runpy.run_path(str(SCRIPT), run_name='mirror_manager_test')
        glob = module['main'].__globals__
        with tempfile.TemporaryDirectory() as tmp:
            mirror = Path(tmp) / 'mirror.git'
            mirror.mkdir()
            glob['run'] = lambda *args, capture=False: 'https://evil.example.com/team/repo.git\n'
            with self.assertRaisesRegex(ValueError, 'does not match the canonical remote'):
                glob['mirror_remote_identity'](mirror, 'https://git.example.com/team/repo.git')

    def test_mirror_refuses_a_shallow_or_partial_mirror(self):
        module = runpy.run_path(str(SCRIPT), run_name='mirror_manager_test')
        glob = module['main'].__globals__
        glob['mirror_run'] = lambda *args: 'true' if 'rev-parse' in args else ''
        with tempfile.TemporaryDirectory() as tmp:
            mirror = Path(tmp) / 'mirror.git'
            mirror.mkdir()
            (mirror / 'shallow').write_text('deadbeef\n', encoding='utf-8')
            with self.assertRaisesRegex(ValueError, 'shallow'):
                glob['mirror_verify_complete'](mirror)
        with tempfile.TemporaryDirectory() as tmp:
            mirror = Path(tmp) / 'mirror.git'
            mirror.mkdir()
            alternates = mirror / 'objects' / 'info'
            alternates.mkdir(parents=True)
            (alternates / 'alternates').write_text('/elsewhere/objects\n', encoding='utf-8')
            with self.assertRaisesRegex(ValueError, 'borrows objects'):
                glob['mirror_verify_complete'](mirror)

    def test_mirror_fetch_requires_free_disk_space(self):
        module = runpy.run_path(str(SCRIPT), run_name='mirror_manager_test')
        glob = module['main'].__globals__
        with tempfile.TemporaryDirectory() as tmp:
            glob['MIRROR_MIN_FREE_BYTES'] = 1 << 40
            with mock.patch('os.statvfs') as statvfs:
                statvfs.return_value = type('Stat', (), {'f_bavail': 1, 'f_frsize': 1})()
                with self.assertRaisesRegex(ValueError, 'insufficient free space'):
                    glob['mirror_disk_headroom'](Path(tmp))

if __name__ == '__main__':
    unittest.main()
