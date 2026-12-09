"""Local upload contract test. A fake ssh consumes the archive; no server is contacted."""
import io
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
HELPER = ROOT / 'deploy-taskdeck.local.sh'
EXPECTED = {'Dockerfile.projects', 'Dockerfile.projects.dockerignore', 'external-ini.py',
            'project-entrypoint.sh', 'taskdeck-projects.py', 'projects-smoke.ini',
            'projects-smoke.py', 'manager.sh', 'PROJECTS.md', 'PROJECTS-ISOLATION.md'}


class UploadBundleTest(unittest.TestCase):
    def test_upload_sends_only_named_regular_files(self):
        if not HELPER.is_file():
            self.skipTest('local-only upload helper is not present')
        with tempfile.TemporaryDirectory(prefix='taskdeck-upload-test-') as tmp:
            fake_ssh = Path(tmp) / 'ssh'
            fake_ssh.write_text('#!/bin/sh\nexec cat\n', encoding='utf-8')
            fake_ssh.chmod(0o700)
            env = dict(os.environ, PATH=tmp + os.pathsep + os.environ.get('PATH', ''))
            result = subprocess.run(['bash', str(HELPER), '--target', 'fixture'],
                                    cwd=ROOT, env=env, stdout=subprocess.PIPE,
                                    stderr=subprocess.PIPE, timeout=20, check=True)
            with tarfile.open(fileobj=io.BytesIO(result.stdout), mode='r:') as archive:
                entries = archive.getmembers()
                self.assertEqual({entry.name for entry in entries}, EXPECTED)
                self.assertEqual(len(entries), len(EXPECTED))
                self.assertTrue(all(entry.isfile() for entry in entries))


if __name__ == '__main__':
    unittest.main()
