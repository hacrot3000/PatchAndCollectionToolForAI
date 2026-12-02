import json
import pathlib
import tempfile
import unittest
import subprocess
import sys
import cache_ab_report as report

def trace(tid, session, sample="success=true; input=100; read=80; comparable=true", pipeline="provider_request", backend=""):
    return {"trace_id":tid,"session_id":session,"created_at":"2026-12-02T00:00:00Z","action":pipeline,
            "provider_id":"p","model_id":"m","events":[
            {"event":"request.built","api_type":"responses","context_mode":"stateless"},
            {"event":"cache.sample","safe_message":sample,"duration_ms":100},
            {"event":"cache.backend_hints","safe_message":backend}]}

class CacheABTests(unittest.TestCase):
    def write(self, folder, name, traces):
        p=pathlib.Path(folder)/name
        p.write_text(json.dumps({"format":"taskdeck.agent.debug.report.v1","capture_mode":"automatic_safe_metadata","provider_traces":traces}))
        return p

    def test_weighted_zero_missing_and_pipeline(self):
        with tempfile.TemporaryDirectory() as d:
            p=self.write(d,"a.json",[trace("1","s"),trace("2","s","success=true; input=300; read=0; comparable=true"),
                trace("3","s","success=true; input=100; read=unreported; comparable=false"),
                trace("4","s",pipeline="unified_provider_attempt")])
            rows,warnings,ids,sessions=report.load([p,p])
            self.assertEqual(len(rows),4)
            self.assertEqual(ids,{"1","2","3","4"})
            self.assertEqual(sessions,{"s"})
            result={scope[-1]:r for scope,r in report.summarize(rows,0).items()}
            self.assertEqual(result["legacy"]["weighted_hit_pct"],20)
            self.assertEqual(result["legacy"]["near_zero_count"],1)
            self.assertEqual(result["legacy"]["excluded_success"],1)
            self.assertEqual(result["unified"]["weighted_hit_pct"],80)

    def test_conflicts_overlap_even_when_sample_invalid(self):
        with tempfile.TemporaryDirectory() as d:
            a=self.write(d,"a.json",[trace("1","shared","bad"),trace("2","a")])
            b=self.write(d,"b.json",[trace("3","shared"),trace("2","b","success=true; input=100; read=0; comparable=true")])
            rows,warnings,_,_=report.load([a,b])
            self.assertNotIn("2",rows)
            self.assertEqual(warnings["conflicting_trace_ids"],1)
            run=subprocess.run([sys.executable,str(pathlib.Path(report.__file__)),"--a",str(a),"--b",str(b)],capture_output=True,text=True)
            self.assertEqual(run.returncode,2)

    def test_backend_transitions_no_missing_inference(self):
        a="X-Upstream-Id=0123456789abcdef"
        b="X-Upstream-Id=1111111111111111"
        values=[a,b,"",b,b]
        rows={str(i):report.parse(trace(str(i),"s",backend=v)) for i,v in enumerate(values)}
        summary=next(iter(report.summarize(rows,0).values()))
        self.assertEqual(summary["backend_hint_counts"]["X-Upstream-Id"],{"reported":4,"comparable_transitions":2,"changed":1})

    def test_single_report_stable_reused_and_key_breakdown(self):
        rows=[]
        for i,(read,connection,key) in enumerate([(0,"reused",False),(80,"reused",True),(0,"new",True)]):
            r=trace(str(i),"s",f"success=true; input=100; read={read}; comparable=true")
            r["events"] += [
                {"event":"cache.prefix_quality","safe_message":"previous_coverage=100.00%; current_coverage=99.50%; common_segment_bytes=16000; reason=append_only; signal="+("zero_read_stable_local_prefix" if not read else "none")},
                {"event":"cache.connection","safe_message":"http1_connection="+connection},
                {"event":"affinity.header","safe_message":"session affinity sent; fingerprint=0123456789abcdef; headers=X-Session-Id,X-Session-Affinity,Session_id"}]
            if key:
                r["events"].append({"event":"affinity.cache_key","safe_message":"prompt_cache_key present; fingerprint=0123456789abcdef"})
            rows.append(r)
        with tempfile.TemporaryDirectory() as d:
            p=self.write(d,"report.json",rows)
            run=subprocess.run([sys.executable,str(pathlib.Path(report.__file__)),"--report",str(p)],capture_output=True,text=True)
            self.assertEqual(run.returncode,0,run.stderr)
            out=json.loads(run.stdout)
            summary=out["strata"][0]["summary"]
            self.assertEqual(out["warmup_per_session"],0)
            self.assertEqual(summary["stable_prefix_connection_breakdown"]["http1_connection=reused"],{"samples":2,"zero_read":1,"zero_read_pct":50,"weighted_hit_pct":40})
            self.assertEqual(summary["stable_prefix_key_hint_breakdown"]["both_match"]["samples"],2)
            self.assertEqual(summary["stable_prefix_key_hint_breakdown"]["header_observed_only"]["zero_read"],1)
            self.assertNotIn("0123456789abcdef",run.stdout)

    def test_invalid_comparable_and_warmup(self):
        self.assertIsNone(report.parse(trace("x","s","success=true; input=100; read=101; comparable=true")))
        self.assertIsNone(report.parse(trace("x","s","success=true; input=99999999999999; read=0; comparable=true")))
        rows={str(i):report.parse(trace(str(i),"s")) for i in range(3)}
        self.assertEqual(next(iter(report.summarize(rows,1).values()))["comparable"],2)

if __name__=="__main__":
    unittest.main()
