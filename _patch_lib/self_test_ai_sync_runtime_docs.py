#!/usr/bin/env python3
"""Regression: sync docs from installed runtime, not workspace shadow files."""
import json
import tempfile
import zipfile
from pathlib import Path
from unittest.mock import patch

import python_patch_ai_sync as sync

with tempfile.TemporaryDirectory() as td:
    base = Path(td)
    root = base / "workspace"
    runtime = base / "release" / "patchtool"
    root.mkdir()
    for rel in sync.SYNC_DOCS:
        target = runtime / Path(rel).relative_to("tools")
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(("runtime:" + rel).encode())
    shadow = root / "tools/_patch_lib/docs/DATABASE_SELECT_ACTIVE_BUILDER.md"
    shadow.parent.mkdir(parents=True)
    shadow.write_text("wrong workspace contract")
    with patch.object(sync, "__file__", str(runtime / "_patch_lib/python_patch_ai_sync.py")):
        ctx = {"agent_id": "runtime-test", "request_full_sync": True}
        decision = sync.decide_sync(root, ai_context=ctx, channel="collect")
        artifact = root / "result.zip"
        with zipfile.ZipFile(artifact, "w") as zf:
            manifest = sync.write_sync_bundle_to_zip(zf, root, decision)
        assert manifest["full_update_attached"] and manifest["documents_complete"]
        with zipfile.ZipFile(artifact) as zf:
            for rel in sync.SYNC_DOCS:
                assert zf.read("AI_TOOL_SYNC/docs/" + rel) == ("runtime:" + rel).encode()
        sync.mark_sync_delivered(root, decision, artifact=artifact.name)
        assert not sync.decide_sync(root, ai_context={"agent_id": "runtime-test"}, channel="collect").attach
        (runtime / "_patch_lib/docs/DATABASE_SELECT_ACTIVE_BUILDER.md").unlink()
        decision = sync.decide_sync(root, ai_context=ctx, channel="collect")
        with zipfile.ZipFile(artifact, "w") as zf:
            manifest = sync.write_sync_bundle_to_zip(zf, root, decision)
        assert not manifest["full_update_attached"] and not manifest["documents_complete"]
        assert "next_request_ai_context" not in manifest
        assert str(shadow.relative_to(root)) in manifest["missing_documents"]
        sync.mark_sync_delivered(root, decision, artifact=artifact.name)
        assert sync.decide_sync(root, ai_context={"agent_id": "runtime-test"}, channel="collect").attach
print("PASS: runtime AI sync documents and incomplete-delivery protection")
