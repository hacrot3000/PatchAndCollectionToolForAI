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


if __name__ == '__main__':
    unittest.main()
