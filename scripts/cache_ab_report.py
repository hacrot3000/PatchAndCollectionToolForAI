#!/usr/bin/env python3
"""Offline, metadata-only TaskDeck cache experiment; Python 3 standard library."""
import argparse
import collections
import json
import math
import pathlib
import re
import statistics

SAMPLE = re.compile(r"success=(true|false); input=(unreported|[0-9]+); read=(unreported|[0-9]+); comparable=(true|false)")
LIMIT = 2 << 20

def load(paths):
    traces, conflicts, warnings = {}, set(), collections.Counter()
    for path in paths:
        with pathlib.Path(path).open("rb") as f:
            raw = f.read(LIMIT + 1)
        if len(raw) > LIMIT:
            raise ValueError("report exceeds 2 MiB")
        report = json.loads(raw)
        if report.get("format") != "taskdeck.agent.debug.report.v1" or report.get("capture_mode") != "automatic_safe_metadata":
            raise ValueError("expected default redacted TaskDeck AI Debug report")
        warnings["truncated_exports"] += bool(report.get("traces_truncated"))
        for t in report.get("provider_traces", []):
            tid = t.get("trace_id")
            if not isinstance(tid, str) or not tid:
                warnings["missing_trace_id"] += 1
                continue
            if t.get("action") not in ("provider_request", "unified_provider_attempt"):
                continue
            row = parse(t)
            if row is None:
                warnings["incomplete_or_unsupported_trace"] += 1
                continue
            if tid in traces and traces[tid] != row:
                conflicts.add(tid)
            else:
                traces[tid] = row
    for tid in conflicts:
        traces.pop(tid, None)
    warnings["conflicting_trace_ids"] = len(conflicts)
    return traces, dict(warnings)

def parse(t):
    if t.get("dropped_events"):
        return None
    events = t.get("events", [])
    def one(name):
        rows = [e for e in events if e.get("event") == name]
        return rows[0] if len(rows) == 1 else {}
    built, sample = one("request.built"), one("cache.sample")
    m = SAMPLE.fullmatch(sample.get("safe_message", ""))
    if not built or not m or not t.get("session_id") or not t.get("created_at"):
        return None
    scope = (t.get("provider_id") or built.get("provider_id"), t.get("model_id") or built.get("model_id"), built.get("api_type"), built.get("reasoning", ""), built.get("context_mode"), built.get("streaming", False), "unified" if t.get("action") == "unified_provider_attempt" else "legacy")
    if not all(scope[i] for i in (0, 1, 2, 4)):
        return None
    success, inp, read, comparable = m.groups()
    inp = None if inp == "unreported" else int(inp)
    read = None if read == "unreported" else int(read)
    if comparable == "true" and not (success == "true" and inp is not None and read is not None and 0 <= read <= inp <= 10**9 and inp > 0):
        return None
    quality = one("cache.prefix_quality").get("safe_message", "")
    conn = one("cache.connection").get("safe_message", "")
    duration = sample.get("duration_ms")
    return dict(scope=scope, session=t["session_id"], created=t["created_at"], success=success == "true", comparable=comparable == "true", input=inp, read=read,
                ms=duration if type(duration) is int and duration >= 0 else None,
                stable_zero="signal=zero_read_stable_local_prefix" in quality,
                connection=conn if conn in ("http1_connection=new", "http1_connection=reused", "http1_connection=unobserved") else "unreported")

def summarize(rows, warmup):
    groups = collections.defaultdict(list)
    for tid, row in rows.items():
        groups[row["scope"]].append((tid, row))
    result = {}
    for scope, group in sorted(groups.items()):
        seen, kept = collections.Counter(), []
        for _, row in sorted(group, key=lambda item: (item[1]["created"], item[0])):
            if row["success"]:
                seen[row["session"]] += 1
                if seen[row["session"]] <= warmup:
                    continue
            kept.append(row)
        valid = [r for r in kept if r["comparable"]]
        total = sum(r["input"] for r in valid)
        read = sum(r["read"] for r in valid)
        nz = sum(r["read"] * 100 < r["input"] for r in valid)
        durations = sorted(r["ms"] for r in kept if r["success"] and r["ms"] is not None)
        result[scope] = dict(observed=len(group), retained=len(kept), warmup_removed=len(group)-len(kept),
            successful=sum(r["success"] for r in kept), failed=sum(not r["success"] for r in kept),
            comparable=len(valid), excluded_success=sum(r["success"] and not r["comparable"] for r in kept),
            input_tokens=total, read_tokens=read, uncached_tokens=total-read,
            weighted_hit_pct=100*read/total if total else None,
            near_zero_count=nz, near_zero_pct=100*nz/len(valid) if valid else None,
            zero_near_zero_upper95_pct=100*(1-0.05**(1/len(valid))) if valid and nz == 0 else None,
            stable_prefix_zero=sum(r["stable_zero"] and r["read"] == 0 for r in valid),
            connection_states=dict(collections.Counter(r["connection"] for r in kept)),
            latency_samples=len(durations), median_ms=statistics.median(durations) if durations else None,
            p95_ms=durations[math.ceil(.95*len(durations))-1] if durations else None)
    return result

def compare(a,b,warmup):
    overlap = set(a)&set(b)
    session_overlap = {r["session"] for r in a.values()} & {r["session"] for r in b.values()}
    if overlap or session_overlap:
        raise ValueError("A/B arms share trace IDs or sessions; use independent conversations")
    aa,bb=summarize(a,warmup),summarize(b,warmup)
    rows=[]
    for scope in sorted(set(aa)|set(bb)):
        left,right=aa.get(scope),bb.get(scope)
        delta=None
        if left and right and left["weighted_hit_pct"] is not None and right["weighted_hit_pct"] is not None:
            delta=right["weighted_hit_pct"]-left["weighted_hit_pct"]
        rows.append(dict(scope=dict(zip(("provider","model","api","effort","context","stream","pipeline"),scope)),A=left,B=right,weighted_delta_pp=delta,
            smoke_sample_ok=bool(left and right and left["comparable"]>=20 and right["comparable"]>=20)))
    return rows

def main():
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--a",nargs="+",required=True,help="baseline redacted exports")
    ap.add_argument("--b",nargs="+",required=True,help="experiment redacted exports")
    ap.add_argument("--warmup",type=int,default=1,help="exclude first N observed successes per session/stratum")
    args=ap.parse_args()
    if args.warmup<0: ap.error("warmup must be nonnegative")
    try:
        a,wa=load(args.a);b,wb=load(args.b)
        rows=compare(a,b,args.warmup)
    except (OSError,ValueError,TypeError,KeyError) as e:
        ap.exit(2,"Invalid/incompatible export or overlapping experiment arms. Check file format and isolation.\n")
    print(json.dumps(dict(A_warnings=wa,B_warnings=wb,warmup_per_session=args.warmup,
        note="Observed trace windows only; manually verify identical workloads, credential/endpoint/config except tested variable and complete warmup. Truncation or missing samples bias comparisons. No causal or live acceptance claim.",strata=rows),indent=2))

if __name__=="__main__":
    main()
