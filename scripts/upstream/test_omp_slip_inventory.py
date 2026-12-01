#!/usr/bin/env python3
"""Synthetic unit tests only; no private journals or provider calls."""
import json
import unittest

from omp_slip_inventory import aggregate, receipt_class


def call(cid, message, compact=False, **extra):
    keys = ("s", "r", "q", "x", "e") if compact else (
        "status", "reason_code", "patch_queued", "patch_executed", "message")
    data = dict(zip(keys, ("REJECTED", "UCE_INVALID", False, False, message)))
    return dict(call_id=cid, name="taskdeck_edit", status="rejected",
                arguments_sha256="a" * 64, result=json.dumps(data), **extra)


class SlipInventoryTests(unittest.TestCase):
    def test_real_runtime_codes_and_compact_ack(self):
        first = call("a", "code=UCE_BAD_REF slip=missing_ref next=targeted COLLECT")
        second = call("b", "code=UCE_SYNTAX slip=body_frame op=OP1 next=use + rows",
                      compact=True, feedback_sent=True, feedback_status="acknowledged")
        third = call("c", "code=UCE_UNKNOWN_OP slip=unknown_op next=use UCE")
        unknown = call("d", "code=UCE_SCOPE next=targeted COLLECT")
        summary = aggregate([{"id": "private-session", "patch_archive_parts": 1,
                              "tool_calls": [first, second, third, unknown]}])
        self.assertEqual(summary["classes"], {"body_frame": 1, "missing_ref": 1,
                                             "unknown_op": 1, "unclassified": 1})
        self.assertEqual(summary["acknowledged_classes"], {"body_frame": 1})
        self.assertEqual(summary["sessions_with_excluded_archives"], 1)
        self.assertFalse(summary["production_frequency_claim"])
        self.assertNotIn("private-session", json.dumps(summary))

    def test_refuse_native_attempt_mixed_receipt_or_invalid_digest(self):
        native = call("a", "code=UCE_SYNTAX slip=body_frame", queue_path="patchs/p.zip")
        self.assertIsNone(receipt_class(native))
        item = call("b", "code=UCE_SYNTAX slip=body_frame")
        item["arguments_sha256"] = "invalid"
        self.assertIsNone(receipt_class(item))
        item = call("c", "code=UCE_SYNTAX slip=body_frame")
        data = json.loads(item["result"])
        data["s"] = "REJECTED"
        item["result"] = json.dumps(data)
        self.assertIsNone(receipt_class(item))

    def test_duplicate_session_and_call_refused(self):
        item = call("a", "code=UCE_SYNTAX slip=body_frame")
        sample = {"id": "s", "tool_calls": [item]}
        with self.assertRaises(ValueError):
            aggregate([sample, sample])
        with self.assertRaises(ValueError):
            aggregate([{"id": "s", "tool_calls": [item, item]}])


if __name__ == "__main__":
    unittest.main()
