#!/usr/bin/env python3
"""Render reviewable installation artifacts only. Does not install/load/listen.
The parent must authorize copying these artifacts, mirror initialization, secrets,
launchd loading, and secure forwarding separately.
"""
import argparse,hashlib,json,os
from pathlib import Path
import plistlib,shlex,sys
from keinemagie_autodeploy import ORIGIN,SHA_RE,need
import re

def main():
 p=argparse.ArgumentParser(description=__doc__)
 for name in ('output','installed-root','state','baseline','compatibility-baseline','guard-installation','helper-image'):
  p.add_argument('--'+name,required=True)
 p.add_argument('--workflow-id',type=int,required=True)
 args=p.parse_args();os.umask(0o077)
 root=Path(args.installed_root);state=Path(args.state);out=Path(args.output)
 need(root.is_absolute() and state.is_absolute() and out.is_absolute(),'absolute paths')
 need(re.fullmatch(SHA_RE,args.baseline) and re.fullmatch(SHA_RE,args.compatibility_baseline),'reviewed SHA baselines')
 need(args.workflow_id>0,'workflow ID')
 need(re.fullmatch(r'python@sha256:[0-9a-f]{64}',args.helper_image),'pinned helper')
 out.mkdir(mode=0o700,parents=True,exist_ok=False)
 source=Path(__file__).resolve().parents[1]
 def digest(relative):return hashlib.sha256((source/relative).read_bytes()).hexdigest()
 config={'database':str(state/'queue.sqlite'),'baseline':args.baseline,'workflow_id':args.workflow_id,
  'compatibility_baseline':args.compatibility_baseline,'receiver_sha256':digest('ops/keinemagie_autodeploy.py'),
  'runner_sha256':digest('ops/keinemagie_lifecycle.py'),'protocol_sha256':digest('server/drain_protocol.go'),
  'code_sha256':{relative:digest('ops/'+relative) for relative in ('keinemagie_acceptance.py',
   'fixtures/registry_drain.py','fixtures/registry_handoff.py','fixtures/drain_peer.py')},
  'secret_file':str(state/'webhook-secret'),'source':str(state/'source.git'),'snapshots':str(state/'snapshots'),
  'acceptance':str(state/'acceptance'),'receipts':str(state/'receipts'),'allowed_ancestors':[args.compatibility_baseline],
  'guard_url':'http://127.0.0.1:7070/status','guard_installation':args.guard_installation,'helper_image':args.helper_image}
 (out/'config.json').write_text(json.dumps(config,indent=2)+'\n')
 for action in ('serve','tick'):
  plist={'Label':'org.keinemagie.autodeploy.'+action,
   'ProgramArguments':[sys.executable,str(root/'ops/keinemagie_autodeploy.py'),'--config',str(state/'config.json'),action],
   'RunAtLoad':True,'WorkingDirectory':str(root),
   'StandardOutPath':str(state/(action+'.stdout')),'StandardErrorPath':str(state/(action+'.stderr')),
   'EnvironmentVariables':{'PATH':'/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin','PYTHONDONTWRITEBYTECODE':'1'}}
  plist.update({'KeepAlive':True,'ThrottleInterval':10} if action=='serve' else {'StartInterval':10})
  (out/(plist['Label']+'.plist')).write_bytes(plistlib.dumps(plist))
 # Render, never execute. Only a new dedicated bare mirror, never the dirty repo.
 mirror=shlex.quote(str(state/'source.git'))
 (out/'initialize-mirror.sh').write_text('#!/bin/sh\nset -eu\numask 077\ntest ! -e '+mirror+'\ngit -c core.hooksPath=/dev/null init --bare '+mirror+'\ngit -C '+mirror+' config remote.origin.url '+shlex.quote(ORIGIN)+'\n')
 (out/'initialize-mirror.sh').chmod(0o700)
 (out/'FORWARDING.txt').write_text('REVIEW REQUIRED; no forwarding is installed.\n'
  'POST /hooks/keinemagie/workflow-run -> http://127.0.0.1:19876/hooks/keinemagie/workflow-run\n'
  'Preserve raw body, Content-Length, X-GitHub-Delivery, X-GitHub-Event, X-Hub-Signature-256.\n'
  'Maximum body 1048576 bytes; reject chunked/duplicate headers; request deadline <=10s.\n'
  'The current api.tinyserve.org route points directly to host.docker.internal:7072.\n'
  'A separately authorized secure daemon forwarding extension or private ingress is required.\n'
  'A container cannot reach this loopback listener through host.docker.internal alone.\n')
 print(out)
if __name__=='__main__':main()
