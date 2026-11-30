"""Offline runner tests; no Docker, provider calls or production mounts."""
import importlib.util
import pathlib
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[1]
spec = importlib.util.spec_from_file_location('lifecycle', ROOT / 'keinemagie_lifecycle.py')
m = importlib.util.module_from_spec(spec)
if spec.loader and spec.origin and pathlib.Path(spec.origin).exists():
    spec.loader.exec_module(m)

class ProtocolTests(unittest.TestCase):
    def test_coach_exception_is_exactly_pinned(self):
        self.assertEqual(m.COACH_PATH_SHA256, '77bb58113ae335fe71c478754abab9f38f5eba2a2caeb529cdd95cf636812a83')

    def test_lossless_json_preserves_unknown_values_types_and_numeric_lexemes(self):
        self.assertEqual(m.lossless_json(b'{"unknown":{"b":[1,true,null],"a":2}}'),
                         m.lossless_json(b'{"unknown":{"a":2,"b":[1,true,null]}}'))
        for left,right in [('1','true'),('0','false'),('1','1.0'),('1.0','1e0'),
                           ('-0','0'),('9007199254740992','9007199254740993'),
                           ('[1,2]','[2,1]'),('{"x":1}','{"y":1}'),
                           ('1.00000000000000001','1.00000000000000002')]:
            with self.subTest(left=left,right=right):
                self.assertNotEqual(m.lossless_json(left),m.lossless_json(right))
        for raw in ('{"x":{"a":1,"a":1}}','NaN','Infinity','-Infinity'):
            with self.subTest(raw=raw),self.assertRaises(ValueError):m.lossless_json(raw)

    def test_classification_preserves_ambiguous_job_and_hold(self):
        self.assertTrue(hasattr(m, 'classify'), 'offline classifier missing')
        with tempfile.TemporaryDirectory() as d:
            r = pathlib.Path(d)
            (r / 'podcasts').mkdir()
            b = b'{"jobs":[{"id":"x","owner":"y","state":"failed","resume_pending":true}],"budgets":{"y":{"attempts":3}}}'
            (r / 'podcasts/jobs.json').write_bytes(b)
            result = m.classify(r)
            self.assertFalse(result['safe_to_start'])
            self.assertEqual(result['podcast_quarantined'], 1)
            self.assertEqual((r / 'podcasts/jobs.json').read_bytes(), b)

    def test_terminal_summary_rejection_is_inert_not_resume_authority(self):
        import json, copy
        job = {'id':'x','owner':'y','state':'failed','resume_pending':True,
               'error_code':'provider_outcome_uncertain','translation_pending':True,
               'claim':'','summary':{'state':'pending'},
               'summary_work':{'only':True,'attempted':False,'steps':[]},
               'resume':{'complete':True},
               'segments':[{'text':'Hallo','translation':'Привет','start':0,'end':1}]}
        with tempfile.TemporaryDirectory() as d:
            r=pathlib.Path(d);(r/'podcasts').mkdir();path=r/'podcasts/jobs.json'
            raw=json.dumps({'jobs':[job],'budgets':{}}).encode();path.write_bytes(raw)
            self.assertFalse(m.classify(r)['safe_to_start'])
            (r/'lifecycle').mkdir()
            records=[{'version':1,'pid':3,'generation':'current','state':s} for s in ('running','fenced','complete')]
            for name,record in zip(('process','maintenance','complete'),records):(r/'lifecycle'/f'{name}.json').write_text(json.dumps(record))
            accepted=m.classify(r)
            self.assertTrue(accepted['safe_to_start'])
            self.assertEqual(path.read_bytes(),raw)
            (r/'lifecycle/complete.json').write_text(json.dumps({**records[2],'generation':'stale'}))
            self.assertFalse(m.classify(r)['safe_to_start'])
            with self.assertRaises(RuntimeError):m.offline_release(r,r/'archive',accepted,'test-token')
            (r/'lifecycle/complete.json').write_text(json.dumps(records[2]))
            self.assertEqual(path.read_bytes(),raw)
            for key,value in [('state','queued'),('state','translating'),('claim','active'),
                              ('summary_work',{'only':True,'attempted':True,'steps':[]}),
                              ('summary_work',{'only':False,'attempted':False,'steps':[]}),
                              ('segments',[]),('resume',{'complete':False}),
                              ('error_code','other')]:
                other=copy.deepcopy(job);other[key]=value
                path.write_text(json.dumps({'jobs':[other],'budgets':{}}))
                with self.subTest(key=key,value=value):self.assertFalse(m.classify(r)['safe_to_start'])

    def test_ack_requires_matching_all_three_records(self):
        records = [{"version": 1, "pid": 3, "generation": "generation", "state": s}
                   for s in ('running', 'fenced', 'complete')]
        self.assertTrue(m.valid_ack(*records))
        records[2]['generation'] = 'stale'
        self.assertFalse(m.valid_ack(*records))

    def test_ack_rejects_boolean_pid_and_version(self):
        for key in ('pid', 'version'):
            records = [{"version": 1, "pid": 1, "generation": "generation", "state": state}
                       for state in ('running', 'fenced', 'complete')]
            for record in records:
                record[key] = True
            self.assertFalse(m.valid_ack(*records))

    def test_offline_release_keeps_barrier_for_quarantined_podcast(self):
        with tempfile.TemporaryDirectory() as d:
            r = pathlib.Path(d)
            (r / 'lifecycle').mkdir()
            (r / 'lifecycle/maintenance.json').write_bytes(b'bootstrap')
            with self.assertRaises(RuntimeError):
                m.offline_release(r, r / 'archive', {'safe_to_start': False})
            self.assertEqual((r / 'lifecycle/maintenance.json').read_bytes(), b'bootstrap')

if __name__ == '__main__':
    unittest.main()
