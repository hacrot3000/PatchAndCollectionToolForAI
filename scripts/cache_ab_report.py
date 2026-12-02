#!/usr/bin/env python3
"""Offline, metadata-only TaskDeck cache experiment; Python 3 standard library."""
import argparse
import collections
import json
import math
import pathlib
import re
import statistics

SAMPLE = re.compile(r"success=(true|false); input=(unreported|[0-9]{1,10}); read=(unreported|[0-9]{1,10}); comparable=(true|false)")
BACKEND = re.compile(r"(X-Backend-Id|X-Upstream-Id|X-Provider-Id)=([0-9a-f]{16})")
QUALITY = re.compile(r"previous_coverage=([0-9]{1,3}\.[0-9]{2})%; current_coverage=([0-9]{1,3}\.[0-9]{2})%; common_segment_bytes=([0-9]{1,10}); reason=([a-z_]+); signal=([a-z_]+)")
KEY = re.compile(r"prompt_cache_key present; fingerprint=([0-9a-f]{16})")
HEADER = re.compile(r"session affinity sent; fingerprint=([0-9a-f]{16}); headers=[A-Za-z0-9_,-]+")
LIMIT = 2 << 20

def load(paths):
    traces, conflicts, warnings = {}, set(), collections.Counter()
    observed_ids, observed_sessions = set(), set()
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
            if not isinstance(t, dict):
                warnings["malformed_trace"] += 1
                continue
            if t.get("action") not in ("provider_request", "unified_provider_attempt"):
                continue
            tid = t.get("trace_id")
            session = t.get("session_id")
            if isinstance(session, str) and session:
                observed_sessions.add(session)
            if not isinstance(tid, str) or not tid:
                warnings["missing_trace_id"] += 1
                continue
            observed_ids.add(tid)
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
    return traces, dict(warnings), observed_ids, observed_sessions

def parse(t):
    if t.get("dropped_events"):
        return None
    events = t.get("events", [])
    if not isinstance(events, list) or any(not isinstance(e, dict) for e in events):
        return None
    def one(name):
        rows = [e for e in events if e.get("event") == name]
        return rows[0] if len(rows) == 1 else {}
    built, sample = one("request.built"), one("cache.sample")
    m = SAMPLE.fullmatch(sample.get("safe_message", ""))
    if not built or not m or not t.get("session_id") or not t.get("created_at"):
        return None
    scope = (t.get("provider_id") or built.get("provider_id"), t.get("model_id") or built.get("model_id"), built.get("api_type"), built.get("reasoning", ""), built.get("context_mode"), built.get("streaming", False), "unified" if t.get("action") == "unified_provider_attempt" else "legacy")
    if not all(isinstance(scope[i], str) and scope[i] for i in (0, 1, 2, 4)) or not isinstance(scope[3], str) or type(scope[5]) is not bool:
        return None
    if not isinstance(t["session_id"], str) or not isinstance(t["created_at"], str):
        return None
    success, inp, read, comparable = m.groups()
    inp = None if inp == "unreported" else int(inp)
    read = None if read == "unreported" else int(read)
    if comparable == "true" and not (success == "true" and inp is not None and read is not None and 0 <= read <= inp <= 10**9 and inp > 0):
        return None
    quality = one("cache.prefix_quality").get("safe_message", "")
    q = QUALITY.fullmatch(quality) if isinstance(quality, str) else None
    prefix = "unreported"
    if q and 0 <= float(q[1]) <= 100 and 0 <= float(q[2]) <= 100:
        prefix = "stable" if float(q[1]) >= 95 and int(q[3]) >= 4096 else "changed_or_short"
    key_message = one("affinity.cache_key").get("safe_message", "")
    header_message = one("affinity.header").get("safe_message", "")
    key = KEY.fullmatch(key_message) if isinstance(key_message, str) else None
    header = HEADER.fullmatch(header_message) if isinstance(header_message, str) else None
    # Absence of a diagnostic is not proof that the field was absent on wire.
    key_hint = ("both_match" if key[1] == header[1] else "both_differ") if key and header else ("body_observed" if key else ("header_observed_only" if header else "unreported"))
    conn = one("cache.connection").get("safe_message", "")
    duration = sample.get("duration_ms")
    backend = one("cache.backend_hints").get("safe_message", "")
    backend_parts = dict(BACKEND.findall(backend)) if isinstance(backend, str) else {}
    tail = one("cache.stream_tail").get("safe_message", "")
    return dict(scope=scope, session=t["session_id"], created=t["created_at"], success=success == "true", comparable=comparable == "true", input=inp, read=read,
                ms=duration if type(duration) is int and duration >= 0 else None,
                stable_zero=isinstance(quality, str) and "signal=zero_read_stable_local_prefix" in quality,
                prefix=prefix, key_hint=key_hint,
                connection=conn if conn in ("http1_connection=new", "http1_connection=reused", "http1_connection=unobserved") else "unreported",
                backend=backend_parts, tail=tail if tail in ("tail=already_eof", "tail=drained", "tail=timeout", "tail=byte_limit", "tail=read_error") else "unreported")

def breakdown(rows, field):
    buckets = collections.defaultdict(list)
    for r in rows:
        buckets[r[field]].append(r)
    return {k: dict(samples=len(v), zero_read=sum(r["read"] == 0 for r in v),
                    zero_read_pct=100*sum(r["read"] == 0 for r in v)/len(v),
                    weighted_hit_pct=100*sum(r["read"] for r in v)/sum(r["input"] for r in v))
            for k,v in sorted(buckets.items())}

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
        # Compare consecutive observations within a session only; missing
        # hints never count as a stable backend or a proven change.
        previous, transitions, changed, reported = {}, collections.Counter(), collections.Counter(), collections.Counter()
        for row in kept:
            if not row["success"]:
                continue
            old = previous.get(row["session"], {})
            for name, fingerprint in row["backend"].items():
                reported[name] += 1
                if name in old:
                    transitions[name] += 1
                    changed[name] += old[name] != fingerprint
            previous[row["session"]] = row["backend"]
        result[scope] = dict(observed=len(group), retained=len(kept), warmup_removed=len(group)-len(kept),
            successful=sum(r["success"] for r in kept), failed=sum(not r["success"] for r in kept),
            comparable=len(valid), excluded_success=sum(r["success"] and not r["comparable"] for r in kept),
            input_tokens=total, read_tokens=read, uncached_tokens=total-read,
            weighted_hit_pct=100*read/total if total else None,
            near_zero_count=nz, near_zero_pct=100*nz/len(valid) if valid else None,
            zero_near_zero_upper95_pct=100*(1-0.05**(1/len(valid))) if valid and nz == 0 else None,
            stable_prefix_zero=sum(r["stable_zero"] and r["read"] == 0 for r in valid),
            prefix_breakdown=breakdown(valid,"prefix"),
            stable_prefix_connection_breakdown=breakdown([r for r in valid if r["prefix"]=="stable"],"connection"),
            stable_prefix_key_hint_breakdown=breakdown([r for r in valid if r["prefix"]=="stable"],"key_hint"),
            connection_states=dict(collections.Counter(r["connection"] for r in kept)),
            stream_tail_states=dict(collections.Counter(r["tail"] for r in kept)),
            backend_hint_counts={name:dict(reported=n, comparable_transitions=transitions[name], changed=changed[name]) for name,n in sorted(reported.items())},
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
    ap.add_argument("--a",nargs="+",help="baseline redacted exports")
    ap.add_argument("--b",nargs="+",help="experiment redacted exports")
    ap.add_argument("--report",nargs="+",help="inspect one or more exports without requiring an A/B experiment")
    ap.add_argument("--warmup",type=int,help="exclude first N observed successes per session/stratum (report: 0, A/B: 1)")
    args=ap.parse_args()
    if not ((args.report and not args.a and not args.b) or (args.a and args.b and not args.report)):
        ap.error("choose --report OR both --a and --b")
    if args.warmup is None: args.warmup=0 if args.report else 1
    if args.warmup<0: ap.error("warmup must be nonnegative")
    try:
        if args.report:
            data,warnings,_,_=load(args.report)
            strata=[dict(scope=dict(zip(("provider","model","api","effort","context","stream","pipeline"),scope)),summary=summary) for scope,summary in summarize(data,args.warmup).items()]
            print(json.dumps(dict(warnings=warnings,warmup_per_session=args.warmup,note="Observed trace windows only. Prefix coverage is a local segment comparison, not an upstream token guarantee. Header-only evidence is not proof of missing body key. No causal or live acceptance claim.",strata=strata),indent=2))
            return
        a,wa,aid,asid=load(args.a);b,wb,bid,bsid=load(args.b)
        if aid & bid or asid & bsid:
            raise ValueError("overlapping observed experiment arms")
        rows=compare(a,b,args.warmup)
    except (OSError,ValueError,TypeError,KeyError) as e:
        ap.exit(2,"Invalid/incompatible export or overlapping experiment arms. Check file format and isolation.\n")
    print(json.dumps(dict(A_warnings=wa,B_warnings=wb,warmup_per_session=args.warmup,
        note="Observed trace windows only; manually verify identical workloads, credential/endpoint/config except tested variable and complete warmup. Truncation or missing samples bias comparisons. No causal or live acceptance claim.",strata=rows),indent=2))

if __name__=="__main__":
    main()
