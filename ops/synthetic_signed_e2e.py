#!/usr/bin/env python3
"""Opt-in REAL registry fixture: signed ingress -> queue -> GitHub verifier ->
synthetic artifact acceptance. execute() only records acceptance; no host deploy.
Use an owned, bare mirror and private disposable evidence directory.
"""
import argparse,hashlib,hmac,io,json,sys,uuid
from pathlib import Path
from keinemagie_autodeploy import Queue,Receiver,Verifier,Worker,SourceMirror,HOOK_PATH,WORKFLOW,WORKFLOW_PATH,REPO,gh_api,need
from keinemagie_acceptance import accept

def main():
 p=argparse.ArgumentParser(description=__doc__)
 p.add_argument('--mirror',required=True);p.add_argument('--evidence',required=True)
 p.add_argument('--run',type=int,required=True);p.add_argument('--helper-image',required=True)
 args=p.parse_args();root=Path(args.evidence).resolve();root.mkdir(mode=0o700,parents=True,exist_ok=False)
 run=gh_api('repos/'+REPO+'/actions/runs/'+str(args.run))
 sha=run['head_sha'];workflow_id=run['workflow_id']
 SourceMirror(args.mirror).refresh([sha])
 # Accepted ancestor is used only to drive this synthetic queue; no production DB.
 import subprocess
 baseline=subprocess.check_output(['git','-C',args.mirror,'rev-parse',sha+'^']).decode().strip()
 q=Queue(root/'queue.sqlite',baseline)
 secret=uuid.uuid4().bytes
 body=json.dumps({'action':'completed','repository':{'full_name':REPO},'workflow_run':run}).encode()
 env={'REQUEST_METHOD':'POST','PATH_INFO':HOOK_PATH,'CONTENT_LENGTH':str(len(body)),
 'wsgi.input':io.BytesIO(body),'HTTP_X_GITHUB_EVENT':'workflow_run','HTTP_X_GITHUB_DELIVERY':str(uuid.uuid4()),
 'HTTP_X_HUB_SIGNATURE_256':'sha256='+hmac.new(secret,body,hashlib.sha256).hexdigest()}
 statuses=[];list(Receiver(q,secret,workflow_id)(env,lambda status,headers:statuses.append(status)))
 need(statuses==['202 Accepted'],'signed fixture enqueue')
 class SyntheticRunner:
  def prepare(self,receipt):return accept(receipt,root/'acceptance',args.helper_image)
  def execute(self,evidence):
   (root/'accepted-evidence-path.txt').write_text(str(evidence)+'\n');return True
 Worker(q,Verifier(args.mirror,workflow_id),SyntheticRunner()).tick()
 need(q.jobs()[0]['state']=='succeeded','real signed fixture acceptance did not succeed')
 (root/'result.json').write_text(json.dumps({'signed_ingress':True,'github_verified':True,
  'real_registry_artifact_fixtures':True,'host_lifecycle_invoked':False,'production_actions':0,
  'run':args.run,'sha':sha,'evidence':(root/'accepted-evidence-path.txt').read_text().strip()},indent=2)+'\n')
 print((root/'result.json').read_text());q.db.close()
if __name__=='__main__':main()
