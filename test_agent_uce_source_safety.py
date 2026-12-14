#!/usr/bin/env python3
"""Regression tests for native COLLECT redaction and data-only UCE writes."""
import hashlib
from pathlib import Path
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent / "_patch_lib"))
import python_patch_collect_compat as collect
import python_patch_utils as patch


def digest(data):
    return hashlib.sha256(data).hexdigest()


class AgentUCESourceSafety(unittest.TestCase):
    def test_runtime_expressions_are_exact_source(self):
        source = (
            "import secrets\n"
            "import os\n"
            "token = secrets.token_hex(8)\n"
            "password = os.getenv('DB_PASSWORD')\n"
            "api_key = os.environ['API_KEY']\n"
            "token = secrets.token_urlsafe(32) # runtime\n"
        )
        self.assertEqual(collect._redact_text(source), source)
        with tempfile.TemporaryDirectory() as td:
            root = Path(td).resolve()
            path = root / "source.py"
            path.write_text(source, encoding="utf-8")
            proof = {}
            report = collect._line_reader_action(root, {
                "type": "range", "path": "source.py", "start_line": 3, "end_line": 4,
            }, {}, proof=proof)
            self.assertEqual(proof["source_revision_sha256"], digest(source.encode()))
            self.assertEqual(proof["_uce_raw"], source.encode())
            self.assertEqual((proof["start_line"], proof["end_line"]), (3, 4))
            self.assertEqual(collect._redact_text(report), report)
            self.assertIn("token = secrets.token_hex(8)", report)
            self.assertEqual(collect._sensitive_file_reasons("source.py", path), [])

    def test_java_sanitizer_and_conflict_are_exact_source(self):
        # Synthetic fixture: do not include user project code or credentials.
        mask = r'    cleaned = cleaned.replaceAll("(?m)(\\btoken:\\s*)\"[^\"]*\"", "$1\"<redacted>\"");'
        source = "class Example {\n<<<<<<< HEAD\n    int a = 1;\n=======\n    int a = 2;\n>>>>>>> develop\n" + mask + "\n}\n"
        self.assertEqual(collect._redact_text(source), source)
        with tempfile.TemporaryDirectory() as td:
            root = Path(td).resolve()
            path = root / "Example.java"
            path.write_bytes(source.encode())
            proof = {}
            report = collect._line_reader_action(root, {
                "type": "file", "path": "Example.java",
            }, {}, proof=proof)
            self.assertEqual(proof["source_revision_sha256"], digest(source.encode()))
            self.assertEqual(proof["_uce_raw"], source.encode())
            self.assertEqual(collect._redact_text(report), report)
            self.assertIn("<<<<<<< HEAD", report)
            self.assertIn(mask, report)
            self.assertEqual(collect._sensitive_file_reasons("Example.java", path), [])
        same_line = mask + ' String token = "fixture-secret";'
        redacted = collect._redact_text(same_line)
        self.assertIn(mask, redacted)
        self.assertNotIn("fixture-secret", redacted)
        self.assertNotIn("fixture-secret", collect._redact_text(mask.replace(r'\\s*)\"[^\"]*\""', '"fixture-secret"')))

    def test_numbered_java_source_uses_physical_lines(self):
        source = "class Example {\r\n<<<<<<< HEAD\r\n  int x = 1;\f // \u2028 text\r\n=======\r\n  int x = 2;\r\n>>>>>>> develop\r\n}\r\n"
        with tempfile.TemporaryDirectory() as td:
            root = Path(td).resolve()
            (root / "Example.java").write_bytes(source.encode())
            proof = {}
            report = collect._line_reader_action(root, {
                "type": "range", "path": "Example.java", "start_line": 2, "end_line": 6,
            }, {}, proof=proof)
            self.assertEqual(proof["total_lines"], 7)
            self.assertEqual(proof["_uce_raw"], source.encode())
            self.assertIn("3:   int x = 1;\f // \u2028 text\n4: =======", report)
            self.assertEqual(len(report.split("\n")), 15)

    def test_missing_source_proof_explains_fixed_snapshot_limit(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td).resolve()
            (root / "Large.java").write_bytes(b"// x\n" * (220 * 1024))
            proof = {}
            report = collect._line_reader_action(root, {
                "type": "range", "path": "Large.java", "start_line": 1, "end_line": 1,
            }, {}, proof=proof)
            self.assertNotIn("_uce_raw", proof)
            self.assertIn("SOURCE_SNAPSHOT_TOO_LARGE", report)
            self.assertIn("narrowing rows alone cannot fix", report)
            self.assertNotIn("SOURCE REDACTED", report)

    def test_owner_off_preserves_literal_redaction_markers(self):
        source = 'expected = "[REDACTED]"\nmarker = "<REDACTED>"\npartial = "[TRUNCATED]"\nassert generation == previous\n'
        with tempfile.TemporaryDirectory() as td:
            root = Path(td).resolve()
            (root / "test_example.py").write_bytes(source.encode())
            proof = {}
            report = collect._line_reader_action(root, {
                "type": "range", "path": "test_example.py", "start_line": 1, "end_line": 4,
            }, {}, proof=proof, mask_sensitive_source=False)
            self.assertEqual(proof["_uce_raw"], source.encode())
            self.assertEqual(proof["source_revision_sha256"], digest(source.encode()))
            self.assertTrue(proof["_owner_unmasked_source"])
            self.assertIn('2: marker = "<REDACTED>"', report)
            self.assertNotIn("[UCE SOURCE REDACTED]", report)
            # Exercise the actual report builder with a local synthetic ZIP.
            import io
            import zipfile
            builder = collect.ResultBuilder.__new__(collect.ResultBuilder)
            builder.mask_sensitive_source = False
            builder.limits = {"max_report_bytes": 128 * 1024, "max_total_bytes": 1024 * 1024}
            builder.report_bytes = builder.uce_snapshot_bytes = 0
            builder.reports = []
            with zipfile.ZipFile(io.BytesIO(), "w") as archive:
                builder.zf = archive
                builder.add_report(1, "range", "fixture", report, line_proof=proof)
                meta = builder.reports[0]
                self.assertFalse(meta["truncated"])
                self.assertEqual(meta["source_masking"], "OFF")
                self.assertEqual(archive.read(meta["uce_snapshot"]["archive_path"]), source.encode())

    def test_owner_off_does_not_disclose_protected_key_slice(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td).resolve()
            (root / "example.txt").write_text("-----BEGIN PRIVATE KEY-----\nfixture-key-material\n-----END PRIVATE KEY-----\n", encoding="utf-8")
            proof = {}
            report = collect._line_reader_action(root, {
                "type": "range", "path": "example.txt", "start_line": 2, "end_line": 2,
            }, {}, proof=proof, mask_sensitive_source=False)
            self.assertEqual(proof["uce_no_proof_reason"], "SOURCE_PRIVATE_KEY")
            self.assertNotIn("fixture-key-material", report)
            self.assertNotIn("_uce_raw", proof)

    def test_real_secret_stays_masked_and_proof_is_explicitly_withheld(self):
        for source, hidden in [
            ("token = 'fixture-secret'\n", "fixture-secret"),
            ("password = 'fixture secret with spaces'\n", "fixture secret with spaces"),
            ("token = os.getenv('APP_TOKEN', 'fixture-fallback')\n", "fixture-fallback"),
            ("Authorization: Bearer fixture-bearer\n", "fixture-bearer"),
        ]:
            with self.subTest(source=source):
                self.assertNotIn(hidden, collect._redact_text(source))
                self.assertIn("<REDACTED>", collect._redact_text(source))
        with tempfile.TemporaryDirectory() as td:
            root = Path(td).resolve()
            (root / "mixed.py").write_text("x = 1\npassword = 'fixture-secret'\n", encoding="utf-8")
            proof = {}
            report = collect._line_reader_action(root, {
                "type": "range", "path": "mixed.py", "start_line": 1, "end_line": 1,
            }, {}, proof=proof)
            self.assertNotIn("_uce_raw", proof)
            self.assertNotIn("source_revision_sha256", proof)
            self.assertEqual(proof["uce_no_proof_reason"], "SOURCE_REDACTED")
            self.assertIn("[UCE SOURCE REDACTED]", report)
            self.assertIn("outside the selected rows", report)
            self.assertNotIn("fixture-secret", report)
            self.assertIn("1: x = 1", report)

    def test_invalid_python_candidate_never_modifies_batch(self):
        def op(name, old, new):
            return {"kind": "uce_write", "file": name, "sha256": digest(old),
                    "new_sha256": digest(new), "content": new.decode(), "create": False}
        with tempfile.TemporaryDirectory() as td:
            root = Path(td).resolve()
            first = b"x = 1\n"
            second = b"def f():\n    return 1\n"
            (root / "one.py").write_bytes(first)
            (root / "two.py").write_bytes(second)
            state = patch.apply_ops(root, "syntax", [
                op("one.py", first, b"x = 2\n"),
                op("two.py", second, b"def f():\n    x = 1\n     return x\n"),
            ])
            self.assertTrue(state.failures)
            self.assertIn("UCE_SYNTAX_REGRESSION", state.failures[0].message)
            self.assertIn("IndentationError", state.failures[0].message)
            self.assertEqual((root / "one.py").read_bytes(), first)
            self.assertEqual((root / "two.py").read_bytes(), second)

    def test_invalid_baseline_can_be_repaired_without_execution(self):
        with tempfile.TemporaryDirectory() as td:
            root = Path(td).resolve()
            path = root / "broken.py"
            old = b"def f():\n  x = 1\n   return x\n"
            new = b"raise RuntimeError('must never execute during syntax check')\n"
            path.write_bytes(old)
            state = patch.apply_ops(root, "repair", [{
                "kind": "uce_write", "file": "broken.py", "sha256": digest(old),
                "new_sha256": digest(new), "content": new.decode(), "create": False,
            }])
            self.assertFalse(state.failures)
            self.assertEqual(path.read_bytes(), new)
            self.assertFalse((root / "__pycache__").exists())


if __name__ == "__main__":
    unittest.main()
