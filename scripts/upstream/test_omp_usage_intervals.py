#!/usr/bin/env python3
"""Synthetic checks; no production data or provider calls."""
from copy import deepcopy
import json
import unittest

from omp_usage_intervals import compare


def snapshot(sid, revision, requests, inp, out):
    return {"id": sid, "owner": "private-owner", "workspace": "/private/workspace",
            "project_id": "private-project", "provider_id": "private-provider",
            "model_id": "private-model", "mode": "stateless", "revision": revision,
            "token_usage": {"requests": requests, "input_tokens": inp,
                            "output_tokens": out}, "history": [{"content": "private-source"}]}


class UsageIntervalsTests(unittest.TestCase):
    def setUp(self):
        self.arms = [snapshot("base", 1, 3, 100, 50), snapshot("base", 2, 5, 500, 150),
                     snapshot("candidate", 1, 0, 0, 0), snapshot("candidate", 2, 1, 250, 60)]

    def test_actual_deltas_and_private_aggregate(self):
        result = compare(*self.arms)
        self.assertEqual(result["saved"], {"input_tokens": 150, "output_tokens": 40, "requests": 1})
        self.assertNotIn("private", json.dumps(result))
        self.assertFalse(result["omp_only_attribution"])

    def test_estimated_or_reset_counter_rejected(self):
        for field, value in (("estimated_requests", 1), ("input_tokens", -1), ("requests", 0)):
            arms = deepcopy(self.arms)
            arms[3]["token_usage"][field] = value
            with self.assertRaises(ValueError):
                compare(*arms)

    def test_changed_configuration_or_pending_rejected(self):
        for field, value in (("model_id", "other"), ("turn_binding", {"active": True}),
                             ("provider_selection_history", [{"changed": True}]),
                             ("provider_run", {"phase": "unknown"}), ("id", "base")):
            arms = deepcopy(self.arms)
            arms[3][field] = value
            with self.assertRaises(ValueError):
                compare(*arms)


if __name__ == "__main__":
    unittest.main()
