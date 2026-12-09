#!/usr/bin/env python3
from __future__ import annotations
import hashlib, importlib.util, io, json, os, sys, tarfile, tempfile, zipfile
from unittest.mock import patch
from pathlib import Path
HERE=Path(__file__).resolve(); MOD=HERE.parent/'python_patch_queue_dispatcher.py'
spec=importlib.util.spec_from_file_location('ptv_queue_v678',MOD); m=importlib.util.module_from_spec(spec); sys.modules[spec.name]=m; spec.loader.exec_module(m)

with tempfile.TemporaryDirectory() as td:
    root=Path(td); p=root/'patchs'; p.mkdir()

    # Filename-independent v5 packages, including the user's real naming shapes.
    for name in ['NFC_implement_201_example.zip','OTA_FIX_example.zip','patch_example.zip','other_valid_name.zip']:
        with zipfile.ZipFile(p/name,'w') as z:
            z.writestr('PATCH_TOOL_MANIFEST.json','{}')

    # Root PATCH manifest has precedence even if the package carries a
    # collection request as a nested resource.
    with zipfile.ZipFile(p/'patch_with_collect_resource.zip','w') as z:
        z.writestr('PATCH_TOOL_MANIFEST.json','{}')
        z.writestr('resources/CODE_COLLECTION_REQUEST_helper.json',json.dumps({'id':'nested','actions':[{'type':'overview'}]}))

    # Legacy v4 shapes remain recognized.
    with zipfile.ZipFile(p/'legacy_bundle.zip','w') as z:
        z.writestr('nested/patch_old.py','print("ok")')
    (p/'patch_standalone.py').write_text('print("ok")',encoding='utf-8')
    (p/'marker_standalone.py').write_text('PATCH_NAME="x"\n',encoding='utf-8')
    with tarfile.open(p/'legacy_tar.tgz','w:gz') as tf:
        data=b'print("ok")\n'; info=tarfile.TarInfo('patch_tar.py'); info.size=len(data); tf.addfile(info,io.BytesIO(data))

    with tarfile.open(p/'tool_distribution.tgz','w:gz') as tf:
        for name,data in [
            ('tools/run_python_patches.sh',b'#!/bin/sh\n'),
            ('tools/_patch_lib/self_test.py',b'PATCH_NAME="test only"\n'),
        ]:
            info=tarfile.TarInfo(name); info.size=len(data); tf.addfile(info,io.BytesIO(data))
    with tarfile.open(p/'handoff_archive.tgz','w:gz') as tf:
        for name,data in [('HANDOFF_README.md',b'handoff'),('CURRENT_STATE.md',b'state'),('sample.py',b'PATCH_NAME="x"')]:
            info=tarfile.TarInfo(name); info.size=len(data); tf.addfile(info,io.BytesIO(data))
    with tarfile.open(p/'wrapped_handoff_archive.tgz','w:gz') as tf:
        for name,data in [('bundle/HANDOFF_README.md',b'handoff'),('bundle/CURRENT_STATE.md',b'state'),('bundle/sample.py',b'PATCH_NAME="x"')]:
            info=tarfile.TarInfo(name); info.size=len(data); tf.addfile(info,io.BytesIO(data))

    # Non-patch artifacts must NOT pollute the runnable queue.
    with zipfile.ZipFile(p/'PTV_PASS_HANDOFF.zip','w') as z:
        z.writestr('CURRENT_STATE.md','handoff only')
    with zipfile.ZipFile(p/'python_patch_tool_v6.20.2.zip','w') as z:
        z.writestr('tools/run_python_patches.sh','#!/bin/sh\n')
        z.writestr('tools/_patch_lib/self_test.py','PATCH_NAME=\"test literal only\"\n')
    with zipfile.ZipFile(p/'wrapped_python_patch_tool.zip','w') as z:
        z.writestr('release/tools/run_python_patches.sh','#!/bin/sh\n')
        z.writestr('release/tools/_patch_lib/self_test.py','PATCH_NAME=\"test literal only\"\n')
        z.writestr('release/evidence/CODE_COLLECTION_REQUEST_old.json',json.dumps({'actions':[{'type':'overview'}]}))
    with zipfile.ZipFile(p/'PTV_REALISTIC_HANDOFF.zip','w') as z:
        z.writestr('HANDOFF_README.md','handoff')
        z.writestr('CURRENT_STATE.md','state')
        z.writestr('samples/example.py','PATCH_NAME=\"example only\"\n')
    # A handoff may preserve the original request JSON as evidence. Handoff
    # identity must win over COLLECT discovery or an old request can rerun.
    with zipfile.ZipFile(p/'PTV_HANDOFF_WITH_COLLECT_REQUEST.zip','w') as z:
        z.writestr('bundle/HANDOFF_README.md','handoff')
        z.writestr('bundle/CURRENT_STATE.md','state')
        z.writestr('bundle/evidence/CODE_COLLECTION_REQUEST_old.json',json.dumps({'id':'old','actions':[{'type':'overview'}]}))

    # A readonly collection RESULT can contain collected Python whose filename
    # or source text looks exactly like a legacy PATCH. COLLECTION_MANIFEST is
    # authoritative non-runnable structure and must win before legacy marker
    # fallback, otherwise uploading a result ZIP into patchs/ could execute it.
    with zipfile.ZipFile(p/'m3_collection_result.zip','w') as z:
        z.writestr('COLLECTION_MANIFEST.json','{}')
        z.writestr('collected/patch_example.py','PATCH_NAME="evidence only"\n')
    with zipfile.ZipFile(p/'wrapped_collection_result.zip','w') as z:
        z.writestr('bundle/COLLECTION_MANIFEST.json','{}')
        z.writestr('bundle/collected/patch_nested.py','PATCH_NAME="evidence only"\n')
    # Re-zipping the collection folder on macOS can add __MACOSX/.DS_Store
    # entries outside the wrapper. Metadata must not break result identity and
    # expose collected patch-looking evidence as a runnable legacy PATCH.
    with zipfile.ZipFile(p/'wrapped_collection_result_macos.zip','w') as z:
        z.writestr('bundle/COLLECTION_MANIFEST.json','{}')
        z.writestr('bundle/collected/patch_nested.py','PATCH_NAME="evidence only"\n')
        z.writestr('__MACOSX/._COLLECTION_MANIFEST.json','appledouble')
        z.writestr('bundle/.DS_Store','metadata')
    with zipfile.ZipFile(p/'ambiguous_collection_with_patch_manifest.zip','w') as z:
        z.writestr('COLLECTION_MANIFEST.json','{}')
        z.writestr('PATCH_TOOL_MANIFEST.json','{}')
        z.writestr('patch_payload.py','PATCH_NAME="must not execute"\n')
    # A real v5 PATCH root manifest remains stronger even if the package also
    # carries a collection manifest as a resource/evidence file.
    with zipfile.ZipFile(p/'patch_with_collection_manifest_resource.zip','w') as z:
        z.writestr('PATCH_TOOL_MANIFEST.json','{}')
        z.writestr('resources/COLLECTION_MANIFEST.json','{}')
    (p/'notes.py').write_text('print("not a patch")\n',encoding='utf-8')
    (p/'broken.zip').write_bytes(b'not-a-zip')
    outside=root/'outside_patch.py'; outside.write_text('PATCH_NAME=\"outside\"\n',encoding='utf-8')
    (p/'linked_patch.py').symlink_to(outside)

    # Loose collect JSON is rejected; a malformed collect ZIP stays visibly invalid.
    (p/'CODE_COLLECTION_REQUEST_loose.json').write_text('{"actions":[]}',encoding='utf-8')
    with zipfile.ZipFile(p/'CODE_COLLECTION_REQUEST_bad.zip','w') as z:
        z.writestr('CODE_COLLECTION_REQUEST_bad.json',json.dumps({'actions':[]}))

    # Valid collect remains available.
    with zipfile.ZipFile(p/'collect_good.zip','w') as z:
        z.writestr('CODE_COLLECTION_REQUEST_good.json',json.dumps({'id':'good','actions':[{'type':'overview'}]}))

    items,w=m.discover_queue(root)
    by_name={i.name:i for i in items}
    expected_patch={
        'NFC_implement_201_example.zip','OTA_FIX_example.zip','patch_example.zip','other_valid_name.zip',
        'legacy_bundle.zip','patch_standalone.py','marker_standalone.py','legacy_tar.tgz','patch_with_collect_resource.zip','patch_with_collection_manifest_resource.zip'
    }
    assert expected_patch <= set(by_name), (expected_patch-set(by_name),items,w)
    assert all(by_name[n].kind=='PATCH' for n in expected_patch)
    assert by_name['collect_good.zip'].kind=='COLLECT'
    assert by_name['CODE_COLLECTION_REQUEST_bad.zip'].kind=='COLLECT INVALID'
    for rejected in ['PTV_PASS_HANDOFF.zip','PTV_REALISTIC_HANDOFF.zip','PTV_HANDOFF_WITH_COLLECT_REQUEST.zip','python_patch_tool_v6.20.2.zip','wrapped_python_patch_tool.zip','notes.py','broken.zip','linked_patch.py','tool_distribution.tgz','handoff_archive.tgz','wrapped_handoff_archive.tgz','m3_collection_result.zip','wrapped_collection_result.zip','wrapped_collection_result_macos.zip','ambiguous_collection_with_patch_manifest.zip','CODE_COLLECTION_REQUEST_loose.json']:
        assert rejected not in by_name, (rejected,items,w)
    joined='\n'.join(w)
    assert 'RAW JSON REJECTED' in joined
    assert 'PTV_PASS_HANDOFF.zip' in joined
    assert 'PTV_HANDOFF_WITH_COLLECT_REQUEST.zip' in joined
    assert 'python_patch_tool_v6.20.2.zip' in joined
    assert 'broken.zip' in joined
    assert 'm3_collection_result.zip' in joined and 'collection_result_archive' in joined
    assert 'wrapped_collection_result.zip' in joined
    assert 'wrapped_collection_result_macos.zip' in joined
    assert 'ambiguous_collection_with_patch_manifest.zip' in joined
    assert 'SKIPPED symlink queue entry: patchs/linked_patch.py' in joined

with tempfile.TemporaryDirectory() as td:
    root=Path(td); p=root/'patchs'; p.mkdir()
    approved=p/'approved.zip'
    with zipfile.ZipFile(approved,'w') as z:
        z.writestr('PATCH_TOOL_MANIFEST.json','{}')
    other=p/'other-user.zip'
    other.write_bytes(approved.read_bytes())
    stale=p/'CODE_COLLECTION_REQUEST_patch_recovery_foreign.zip'
    stale.write_bytes(b'foreign recovery input')
    digest=hashlib.sha256(approved.read_bytes()).hexdigest()
    env={"TASKDECK_PATCH_AGENT_EXACT_NAME":approved.name,
         "TASKDECK_PATCH_AGENT_EXACT_SHA256":digest}
    with patch.dict(os.environ,env):
        items,w=m.discover_queue(root)
        assert [i.name for i in items]==[approved.name], (items,w)
        assert not any(other.name in x or stale.name in x for x in w)
        assert other.exists() and stale.exists()
        try:
            m._run_queue(root,select_all=True)
            raise AssertionError("exact mode accepted explicit select-all")
        except m.QueueSafetyError:
            pass
        assert m.main(["--project-root",str(root),"history"])==2
        with patch.object(m,"_configured_auto_selection",side_effect=AssertionError("automatic selection called")), patch.object(m,"_protocol_queue_selection",return_value=(False,None)):
            try:
                m._run_queue(root)
                raise AssertionError("missing protocol accepted")
            except m.QueueSafetyError as exc:
                assert "protocol unavailable" in str(exc), str(exc)
        assert approved.exists() and other.exists() and stale.exists()
        approved.write_bytes(other.read_bytes()+b'changed')
        try:
            m._run_queue(root)
            raise AssertionError("modified digest accepted")
        except m.QueueSafetyError as exc:
            assert "digest changed" in str(exc), str(exc)
    with patch.dict(os.environ,{"TASKDECK_PATCH_AGENT_EXACT_NAME":"../other-user.zip","TASKDECK_PATCH_AGENT_EXACT_SHA256":digest}):
        try:
            m.discover_queue(root)
            raise AssertionError("invalid exact path accepted")
        except m.QueueSafetyError:
            pass
    with patch.dict(os.environ,{"TASKDECK_PATCH_AGENT_EXACT_NAME":"","TASKDECK_PATCH_AGENT_EXACT_SHA256":"","TASKDECK_PATCH_PRESERVE_QUEUE_INPUTS":"1"}):
        m.discover_queue(root)
        assert stale.exists(), "preserve mode deleted a stale recovery input"

with tempfile.TemporaryDirectory() as td:
    root=Path(td); p=root/'patchs'; p.mkdir()
    private=p/('PATCH_CLEAR_TEXT_TASKDECK_PRIVATE_AGENT_'+'a'*32+'_'+'b'*32+'.zip')
    manual=p/'manual.zip'
    with zipfile.ZipFile(private,'w') as z:
        z.writestr('PATCH_TOOL_MANIFEST.json','{}')
    manual.write_bytes(private.read_bytes())
    sha=hashlib.sha256(private.read_bytes()).hexdigest()
    with patch.dict(os.environ,{"TASKDECK_PATCH_AGENT_EXACT_NAME":"","TASKDECK_PATCH_AGENT_EXACT_SHA256":""}):
        items,w=m.discover_queue(root)
        assert [i.name for i in items]==[manual.name]
        assert not any(private.name in x for x in w)
        assert m._bind_recovery_queue_row(root,{"name":private.name,"kind":"PATCH"}) is None
        assert m._delete_indexes(root,[m.QueueItem(private.name,"PATCH")],{0},{0})[2]==[]
        assert private.exists()
    with patch.dict(os.environ,{"TASKDECK_PATCH_AGENT_EXACT_NAME":private.name,"TASKDECK_PATCH_AGENT_EXACT_SHA256":sha}):
        items,w=m.discover_queue(root)
        assert [i.name for i in items]==[private.name]
    assert m._agent_private_report({"selected":[private.name]})
    assert not m._agent_private_report({"selected":[manual.name]})
    assert m._agent_private_report({"private_agent_queue":True})

with tempfile.TemporaryDirectory() as td:
    root=Path(td)
    private='PATCH_CLEAR_TEXT_TASKDECK_PRIVATE_AGENT_'+'a'*32+'_'+'b'*32+'.zip'
    manual='manual.zip'
    privrow={"name":private,"kind":"PATCH","status":"FAIL"}
    manrow={"name":manual,"kind":"PATCH","status":"FAIL"}
    pr={"run_id":"private-run","status":"FAIL","selected":[private],"results":[privrow]}
    mr={"run_id":"manual-run","status":"FAIL","selected":[manual],"results":[manrow]}
    history=root/'artifacts'/'patch_tool'/'history'; history.mkdir(parents=True)
    (history/'2.json').write_text(json.dumps(pr),encoding='utf-8')
    (history/'1.json').write_text(json.dumps(mr),encoding='utf-8')
    (history.parent/'LAST_RUN.json').write_text(json.dumps(pr),encoding='utf-8')
    with patch.dict(os.environ,{"TASKDECK_PATCH_AGENT_EXACT_NAME":"","TASKDECK_PATCH_AGENT_EXACT_SHA256":""}):
        assert len(m._history_entries(root))==2
        assert [d["run_id"] for _,d in m._visible_history_entries(root)]==["manual-run"]
        assert m._find_history_entry(root,"private-run") is None
        assert m._find_history_entry(root,"private-run",internal_safety=True)[1]==pr
        assert m._load_report_by_run_id(root,None)==mr
        assert m.protocol_history_report_view(root,"private-run")["status"]=="not_found"
        assert m._export_history(root,"private-run")==2
        assert m._pin_history(root,"private-run",True)==2
        assert m._delete_history(root,"private-run")==2
        assert m._create_report_support_bundle(root,pr,0) is None
        assert (history/'2.json').exists()
        with patch.object(m,"_unresolved_failure_rows",return_value=[privrow,manrow]):
            assert len(m._merged_failed_recovery_rows(root,pr))==2
            assert m._manual_failed_recovery_rows(root,pr)==[manrow]
            view=m.protocol_resume_view(root,[],pr)
            assert [row["name"] for row in view["failed_items"]]==[manual]
            assert view["summary"]["failed_item"]==""
        assert m._manual_previous(pr) is None
        assert m._agent_private_report({"results":[{"name":manual,"requeued_as":private}]})

# Real rollback requeue collision preserves private classification, including
# repeated retries. Manual queue must not discover or bind the new alias.
with tempfile.TemporaryDirectory() as td:
    root=Path(td); queue=root/'patchs'; queue.mkdir()
    snap=root/'snapshot'; snap.mkdir()
    private='PATCH_CLEAR_TEXT_TASKDECK_PRIVATE_AGENT_'+'a'*32+'_'+'b'*32+'.zip'
    stored=snap/'pkg.zip'
    with zipfile.ZipFile(stored,'w') as z:
        z.writestr('PATCH_TOOL_MANIFEST.json','{}')
    digest=hashlib.sha256(stored.read_bytes()).hexdigest()
    (queue/private).write_bytes(b'occupied')
    replay=m.requeue_packages(root,snap,{private:'pkg.zip'})[private]
    assert replay!=private and m._agent_private_queue_name(replay)
    assert hashlib.sha256((queue/replay).read_bytes()).hexdigest()==digest
    # Replace the directory entry, not the hard-linked snapshot inode.
    (queue/replay).unlink()
    (queue/replay).write_bytes(b'occupied again')
    second=m.requeue_packages(root,snap,{replay:'pkg.zip'})[replay]
    assert second!=replay and m._agent_private_queue_name(second)
    assert m._agent_private_queue_name('RETRY-2026-12-09-2-'+private)
    assert not m._agent_private_queue_name('RETRY-2026-12-09-2-manual.zip')
    manual=queue/'manual.zip'; manual.write_bytes(stored.read_bytes())
    row={"name":private,"requeued_as":second,"kind":"PATCH",
         "patch_result":{"patch_sha256":digest}}
    with patch.dict(os.environ,{"TASKDECK_PATCH_AGENT_EXACT_NAME":"","TASKDECK_PATCH_AGENT_EXACT_SHA256":""}):
        items,w=m.discover_queue(root)
        assert [i.name for i in items]==[manual.name], (items,w)
        assert not any(name in msg for name in (private,replay,second) for msg in w)
        assert m._bind_recovery_queue_row(root,row) is None
        assert m._bind_recovery_queue_row(root,{**row,"requeued_as":manual.name}) is None
        assert m._agent_private_report({"selected":[second]})
    with patch.dict(os.environ,{"TASKDECK_PATCH_AGENT_EXACT_NAME":second,"TASKDECK_PATCH_AGENT_EXACT_SHA256":digest}):
        items,w=m.discover_queue(root)
        assert [i.name for i in items]==[second], (items,w)
        assert m._bind_recovery_queue_row(root,row)["_recovery_queue_name"]==second
    assert (queue/private).read_bytes()==b'occupied'
    assert (queue/replay).read_bytes()==b'occupied again'

print('PASS: v6.20.2 queue recognizes PATCH/COLLECT structurally and skips non-patch artifacts')
