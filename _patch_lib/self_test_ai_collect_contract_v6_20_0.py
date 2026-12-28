#!/usr/bin/env python3
import json
from pathlib import Path
HERE=Path(__file__).resolve().parent; docs=HERE/'docs'
ai=(docs/'AI_USAGE_CONTRACT.md').read_text(encoding='utf-8')
portable=(docs/'PORTABLE_USAGE.md').read_text(encoding='utf-8')
guide=(docs/'CODE_COLLECTION_GUIDE.md').read_text(encoding='utf-8')
schema=json.loads((docs/'COLLECT_ACTION_SCHEMA.json').read_text(encoding='utf-8'))
package=(HERE/'PACKAGE_CONTENTS.txt').read_text(encoding='utf-8')
for text,name in [(ai,'AI_USAGE_CONTRACT.md'),(portable,'PORTABLE_USAGE.md'),(guide,'CODE_COLLECTION_GUIDE.md')]:
    assert 'CODE_COLLECTION_REQUEST' in text,name
    assert './tools/run_python_patches.sh' in text,name
assert 'run_python_patches.sh collect' not in ai.lower()
assert 'at most one `[collect]`' in ai.lower()
assert 'never mix collect and patch' in ai.lower()
assert 'no global queue/selector lock' in ai.lower()
assert 'serializes only the patch source-mutation lane per project' in ai.lower()
assert 'COLLECT_ACTION_SCHEMA.json' in ai and 'COLLECT_ACTION_SCHEMA.json' in guide
expected={'pack','zip','overview','ls','tree','find','search','search_files','content','research','file','range','head','tail','symbol','references','callgraph','dependencies','directory','symbol_graph','decompile','ida','ghidra','database_select','git','command'}
assert set(schema['actions'])==expected,schema['actions']
assert 'historical direct `collect <command>` cli is superseded' in ai.lower()
for alias in ['search_files','content','symbol_graph','decompile']:
    assert alias in guide and alias in ai,alias
assert 'unsupported actions/fields become `collect invalid`' in ai.lower()
assert 'self-contained' in ai.lower() and 'private core' in ai.lower()
for name in ['python_patch_runner.py','python_patch_utils.py','python_patch_readonly_collector.py']:
    assert name in package,name
assert '[PRIMARY - UPLOAD THIS FILE]' in ai
assert 'database_select' in ai and 'DATABASE_SELECT_ACTIVE_BUILDER.md' in ai
assert 'raw sql' in ai.lower() and 'password' in ai.lower()
prompts=json.loads((docs/'AI_STANDARD_PROMPTS.json').read_text(encoding='utf-8'))
for lang in ('vi','en','ru'):
    prompt=prompts[lang]
    assert 'COLLECT FIRST' in prompt and 'nim gateway' in prompt.lower() and 'OPS' in prompt,lang
    assert 'execution=run' in prompt and 'tail_lines' in prompt and 'grep' in prompt,lang
    for marker in ('FILE FIRST','Gemini','.json','Upload','Paste text','Agent Chat'):
        assert marker in prompt,(lang,marker)
    assert 'ví dụ Gemini' not in prompt,lang
    fallback={'vi':'hỏi người dùng có chấp nhận Paste text','en':'ask whether Paste text is acceptable','ru':'спросите разрешение на Paste text'}
    assert fallback[lang] in prompt,lang
    ssh=next(line for line in prompt.splitlines() if line.startswith(('SSH REMOTE','REMOTE SSH')))
    assert 'COLLECT' in ssh and 'profile_name' in ssh and 'argv' in ssh,lang
    assert 'remote_ssh:{' not in ssh and 'remote_ssh {' not in ssh,lang
for doc in (ai,guide,(docs/'PATCH_PACKAGE_GUIDE.md').read_text(encoding='utf-8')):
    assert 'downloadable' in doc and 'Upload' in doc and 'Paste text' in doc
for name in ('AI_USAGE_CONTRACT.md','CODE_COLLECTION_GUIDE.md','PATCH_PACKAGE_GUIDE.md','UCE_AI_CONTRACT.md','AI_TOOL_SYNC_CONTRACT.md'):
    assert 'COLLECT FIRST' in (docs/name).read_text(encoding='utf-8'),name
sync=(HERE/'python_patch_ai_sync.py').read_text(encoding='utf-8')
for name in ('AI_USAGE_CONTRACT.md','CODE_COLLECTION_GUIDE.md','PATCH_PACKAGE_GUIDE.md','AI_TOOL_SYNC_CONTRACT.md'):
    assert 'tools/_patch_lib/docs/'+name in sync,name
print('PASS: v6.20.2 exact self-contained AI COLLECT/PATCH documentation contract')
