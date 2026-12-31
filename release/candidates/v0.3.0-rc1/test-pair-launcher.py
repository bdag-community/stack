#!/usr/bin/env python3
"""Exercise the actual RC1 launcher as an ordinary user. Uses synthetic files only."""
import os,sys,stat,subprocess,hashlib,tempfile
from pathlib import Path
assert os.geteuid()!=0 and __debug__
launcher=Path(sys.argv[1]) if len(sys.argv)>1 else Path(__file__).parent/'runtime/docker/entrypoint-nodeworker.sh'
launcher=launcher.resolve(strict=True)
def fingerprint(d):
 return {str(p.relative_to(d)):(p.lstat().st_mode,os.readlink(p) if p.is_symlink() else hashlib.sha256(p.read_bytes()).hexdigest() if p.is_file() else '-') for p in d.rglob('*')}
def run(mode,code,variant):
 with tempfile.TemporaryDirectory() as td:
  home=Path(td)
  node=home/'nodeworker';node.write_text('#!/bin/sh\necho started-fixture\n');node.chmod(0o700)
  p=home/'data';d=p/'mainnet';d.mkdir(parents=True)
  n=d/'BdagChain';e=d/'bdageth/chaindata';o=d/'.rc1-rejected-native';q=d/'.rc1-rejected-evm'
  (d/'network.key').write_text('fixture')
  (d/'keystore').mkdir();(d/'keystore/test').write_text('fixture')
  def add(path):
   path.mkdir(parents=True);(path/'CURRENT').write_text('MANIFEST-000001\n');(path/'MANIFEST-000001').write_text('fixture')
  if mode!='empty':
   (d/'metaData').write_bytes(b'fixture')
   (d/'peerstore').mkdir()
  if mode=='reset':
   (d/'bdageth/nodes').mkdir(parents=True);(d/'bdageth/nodekey').write_bytes(b'local')
   (d/'bdageth/blobpool').mkdir();(d/'bdageth/transactions.rlp').touch();(d/'recent-peers.json').write_text('[]')
  if mode in ('evm','pair','only-evm-current','native-link','pending-native','ambiguous'):add(e)
  if mode in ('native','pair','only-native-current','evm-link','pending-evm','ambiguous'):add(n)
  if mode in ('pending-native','ambiguous','both-pending','lost-evm'):add(o)
  if mode in ('pending-evm','both-pending','lost-native'):add(q)
  if mode in ('empty-dirs','no-pointers','hidden-no-pointers'):
   n.mkdir();e.mkdir(parents=True)
   if mode=='no-pointers':(n/'000001.sst').touch()
   if mode=='hidden-no-pointers':(e/'.preserve').touch()
  if mode in ('bad-pointer','linked-pointer'):
   add(n);add(e)
   if mode=='bad-pointer':(n/'CURRENT').write_text('')
   else:
    (n/'CURRENT').rename(home/'outside')
    (n/'CURRENT').symlink_to(home/'outside')
  if mode=='managed':(d/'DATASET-MANIFEST.json').write_text('fixture')
  if mode=='receipt':(d/'DATASET-VERIFICATION-RECEIPT.json').write_text('fixture')
  if mode=='only-evm-current':n.mkdir()
  if mode=='only-native-current':e.mkdir(parents=True)
  if mode=='evm-link':
   add(home/'other');e.parent.mkdir();e.symlink_to(home/'other')
  if mode=='native-link':add(home/'other');n.symlink_to(home/'other')
  if mode=='dangling':n.symlink_to(home/'absent')
  if mode=='file':(d/'bdageth').write_text('fixture')
  if mode=='indirect':(home/'junk').mkdir();e.parent.symlink_to(home/'junk')
  if mode=='bad-native':n.write_text('fixture')
  if mode=='dangling-child':e.parent.mkdir();e.symlink_to(home/'absent')
  if mode=='unreadable':e.parent.mkdir();e.parent.chmod(0)
  cfg=home/'node.conf';cfg.write_text('datadir='+str(p)+'\n')
  env={'PATH':'/usr/bin:/bin','HOME':str(home),'BDAG_NETWORK':'mainnet','BDAG_ENABLE_NODE_MINING':'0','BDAG_AUTOMATION_CONTROL_FILE':str(home/'none')}
  if mode=='paused': (home/'none').write_text('{"state": "paused"}')
  args=['--datadir='+str(p),'--configfile='+str(cfg),'--datadir '+str(d)][variant]
  before=fingerprint(d)
  r=subprocess.run(['bash',str(launcher),str(node),'--node-args='+args],env=env,text=True,capture_output=True,timeout=8,cwd=home)
  assert fingerprint(d)==before
  if mode=='unreadable':e.parent.chmod(0o700)
  return r.returncode==code and ('started-fixture'in r.stdout)==(code==0)
if __name__=='__main__':
 ok=['empty','empty-dirs','metadata','reset','pair','pending-native','pending-evm','both-pending']
 stop=['managed','receipt','hidden-no-pointers','no-pointers','bad-pointer','linked-pointer','native','evm','native-link','evm-link','file','dangling','indirect','dangling-child','unreadable','bad-native','only-native-current','only-evm-current','ambiguous','lost-evm','lost-native','paused']
 errors=[(mode,v)for mode in ok+stop for v in range(3)if not run(mode,0 if mode in ok else 78,v)]
 if errors:print('FAIL',sorted(set(m for m,v in errors)),len(errors));sys.exit(1)
 print('PASS',3*len(ok+stop),'launcher checks, verified file preservation')
