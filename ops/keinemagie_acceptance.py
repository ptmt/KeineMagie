#!/usr/bin/env python3
"""Pinned synthetic exact-image acceptance. Never mounts a production resource.

Adapted from the parent's registry drain/handoff scripts. Every invocation gets
unique disposable resources; evidence is written only after both real scripts
exit successfully and their positive observations are validated.
"""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import uuid

HANDOFF_FLAGS = ('startup_intent_handoff','parent_death_before_clearance_retains_barrier',
 'parent_death_after_clearance_retains_intent','root_to_nonroot_handoff',
 'concurrent_owned_unowned_refused','stale_running_replay_refused',
 'private_network_health_200_private_401','preservation_fixtures',
 'ambiguous_receipts_held_byte_identical','synthetic_volumes_archived_and_removed')

def need(ok, reason):
 if not ok: raise ValueError(reason)

def docker(*args):
 return subprocess.check_output(['docker',*args],stderr=subprocess.DEVNULL,timeout=120)

def run_fixture(script, receipt, env, log):
 with log.open('wb') as output:
  result=subprocess.run([sys.executable,str(script),receipt['image'],receipt['source_sha']],
      env=env,stdout=output,stderr=subprocess.STDOUT,timeout=600)
 need(result.returncode == 0,'synthetic artifact fixture failed; retain private logs')

def validate_reports(drain,handoff):
 need(all(drain.get(k) is True for k in ('restart_refused','ack_generation_matched',
  'ack_absent_while_http_and_worker_active','ack_absent_after_http_while_worker_active',
  'terminal_synthetic_job_preserved')), 'drain observations incomplete')
 need(type(drain.get('graceful_exit')) is int and drain['graceful_exit']==0
      and drain.get('tts_status')==200,'natural drain/exit missing')
 need(all(handoff.get(k) is True for k in HANDOFF_FLAGS),'handoff observations incomplete')

def accept(receipt, root, helper_image):
 need(re.fullmatch(r'[0-9a-f]{40}',receipt['source_sha']), 'source SHA')
 need(re.fullmatch(r'ghcr.io/ptmt/diktat-server@sha256:[0-9a-f]{64}',receipt['image']), 'exact trusted CI image')
 need(re.fullmatch(r'python@sha256:[0-9a-f]{64}',helper_image), 'pinned helper')
 root.mkdir(mode=0o700,parents=True,exist_ok=True)
 folder=root/uuid.uuid4().hex;folder.mkdir(mode=0o700)
 prefix='km-auto-synthetic-'+uuid.uuid4().hex
 env=os.environ.copy();env.pop('PYTHONOPTIMIZE',None)
 env.update(KM_PREFIX=prefix,KM_EVIDENCE_ROOT=str(folder.resolve()),KM_HELPER_IMAGE=helper_image,
            KM_RUNNER=str(Path(__file__).with_name('keinemagie_lifecycle.py').resolve()))
 # Pull only immutable image identities. Transient registry errors are safe retries
 # before any lifecycle invocation; fixture failures are policy failures.
 from keinemagie_autodeploy import Retry
 try:
  docker('pull','--platform','linux/arm64',receipt['image']);docker('pull',helper_image)
 except (subprocess.SubprocessError,OSError):
  raise Retry('registry unavailable') from None
 image=json.loads(docker('image','inspect',receipt['image']))[0]
 labels=image.get('Config',{}).get('Labels',{})
 need(image.get('Architecture')=='arm64' and receipt['image'] in image.get('RepoDigests',[])
      and labels.get('org.opencontainers.image.revision')==receipt['source_sha']
      and labels.get('org.opencontainers.image.source')=='https://github.com/ptmt/KeineMagie','exact OCI identity')
 try:
  for name in ('drain','handoff'):
   run_fixture(Path(__file__).parent/'fixtures'/('registry_'+name+'.py'),receipt,env,folder/(name+'.log'))
  drain=json.loads((folder/'drain/result.json').read_bytes())
  handoff=json.loads((folder/'handoff/result.json').read_bytes())
  validate_reports(drain,handoff)
  need(drain['image']==handoff['image']==receipt['image'] and drain['source']==handoff['source_sha']==receipt['source_sha'],'fixture identity')
  evidence={'source_sha':receipt['source_sha'],'image':receipt['image'],
      'startup_maintenance_refused':True,'lifecycle_ack':True,'startup_intent_handoff':True,
      'preservation_fixtures':True,'no_paid_calls':True,
      'reports':{str(p.relative_to(folder)):hashlib.sha256(p.read_bytes()).hexdigest()
                 for p in (folder/'drain/result.json',folder/'handoff/result.json',folder/'drain.log',folder/'handoff.log')}}
  path=folder/'evidence.json';path.write_text(json.dumps(evidence,indent=2)+'\n')
  return path
 finally:
  # Only this invocation's UUID names. No production name, mount, keys or network.
  # Failed fixture resources are disposable; successful logs/tars retained indefinitely.
  for kind,listing in (('container',('ps','-a','--format','{{.Names}}')),('volume',('volume','ls','--format','{{.Name}}'))):
   for name in docker(*listing).decode().splitlines():
    if name.startswith(prefix+'-'):
     if kind=='container':docker('rm','-f',name)
     else:docker('volume','rm',name)
