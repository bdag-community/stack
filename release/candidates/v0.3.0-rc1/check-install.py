#!/usr/bin/env python3
"""Compare a staged runtime with the complete release manifest. Does not start services."""
from pathlib import Path
import json,os,hashlib,re,sys
def require(value,detail):
 if not value:raise SystemExit('Check failed for '+detail)
def verify(p,expected):
 require(p.is_file() and not p.is_symlink(),str(p))
 with p.open('rb') as f:require(hashlib.file_digest(f,'sha256').hexdigest()==expected,str(p))
base=Path(__file__).resolve().parent
runtime=Path(sys.argv[1]) if len(sys.argv)==2 else base/'runtime'
meta=json.loads((base/'BUILD.json').read_text())
require(meta['network']==1404 and meta['runtime_version']=='stack-v0.3.0-rc1','target')
for k,h in meta['runtime_sha256'].items():verify(runtime/k,h)
for k,h in meta['component_sha256'].items():verify(base/k if k=='bdagrig' else runtime/'bin'/k,h)
verify(base/'SOURCE.zip',meta['source_sha256'])
for line in (base/'runtime/modes.txt').read_text().splitlines():
 if not line or line.startswith('#'):continue
 kind,mode,name=line.split(' ',2)
 p=runtime/name
 require(not p.is_symlink() and (p.is_file() if kind=='F' else p.is_dir()) and (p.stat().st_mode&0o7777)==int(mode,8),name)
require(os.access(runtime/'bin/blockdag-node',os.X_OK|os.R_OK),'node permissions')
for k in ('docker-compose.yml','.env.example','ops/config/stack-defaults.env'):
 text=(runtime/k).read_text()
 require(not re.search('BDAG_FRACTAL_(AUTHORITY|PUBLISH|MAINNET_|TRUST|EXPORT|WORK)',text),k)
 require('BDAG_FRACTAL_LIVE_SOURCE' in text and 'BDAG_LIVESEAL_EVERY' in text,k)
require('BDAG_NETWORK:-mainnet' in (runtime/'docker-compose.yml').read_text(),'network default')
print('Verified runtime bytes and permissions, all eleven programs, Mainnet defaults and source archive.')
