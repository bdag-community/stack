#!/usr/bin/env python3
"""Build the portable archive and checksum from this source tree and rebuilt binaries."""
from pathlib import Path
import os,sys,stat,hashlib,tarfile,gzip,json,zipfile,shutil,tempfile
import subprocess
if not __debug__:raise SystemExit('Run with assertions enabled')
os.umask(0o077)
src=Path(__file__).resolve().parent
bindir,out=(Path(v).resolve() for v in sys.argv[1:])
assert not out.is_relative_to(src) and not bindir.is_relative_to(src)
subprocess.run([sys.executable, '-IB', str(src / 'node/scripts/ci/qa.py'), 'plan'],
               cwd=src / 'node', check=True, stdout=subprocess.DEVNULL)
out.mkdir(parents=True,exist_ok=True)
name='bdag-community-v0.3.0-rc1-linux-amd64'
ver='stack-v0.3.0-rc1'
bins='bdagrig blockdag-node nodeworker dashboard dashboard-api node-dashboard mining-pool pool-payer pool-wallet-init pool-schema-init poolworker'.split()
def sha(p):
 with p.open('rb') as f:return hashlib.file_digest(f,'sha256').hexdigest()
def contents(d):
 return {p.relative_to(d).as_posix():sha(p) for p in sorted(d.rglob('*')) if p.is_file()}
def checksum(m):return ''.join(v+'  '+k+'\n' for k,v in sorted(m.items()))
def source_zip(dst):
 with zipfile.ZipFile(dst,'w',compression=zipfile.ZIP_DEFLATED,compresslevel=6) as z:
  for p in sorted(src.rglob('*')):
   rel=p.relative_to(src)
   assert not p.is_symlink() and not set(rel.parts)&{'.git','.env','__pycache__','rebuilt','.cache','node_modules','id_rsa','wallet.json','config.env','node.conf'},rel
   if p.is_dir():continue
   assert p.is_file() and '\n' not in str(p)
   item=zipfile.ZipInfo('source/'+rel.as_posix(),date_time=(2026,12,29,0,0,0))
   item.create_system=3
   executable=p.suffix=='.sh' or p.name=='portable'
   item.external_attr=(stat.S_IFREG|(0o755 if executable else 0o644))<<16
   z.writestr(item,p.read_bytes(),compress_type=zipfile.ZIP_STORED if p.suffix=='.zip' else zipfile.ZIP_DEFLATED,compresslevel=6)
def pack_entry(f):
 assert f.isdir() or f.isreg()
 f.uid=f.gid=0;f.uname=f.gname='';f.mtime=1798502400
 return f
with tempfile.TemporaryDirectory(dir=out) as tmp:
 d=Path(tmp)/name
 rt=d/'runtime'
 shutil.copytree(src/'stack'/'runtime',rt)
 (rt/'bin').mkdir()
 for k in bins:
  p=bindir/k
  assert p.is_file() and not p.is_symlink()
  with p.open('rb') as f: hdr=f.read(20)
  assert hdr[:6]==b'\x7fELF\x02\x01' and hdr[18:20]==b'\x3e\0',k
  shutil.copyfile(p,d/k if k=='bdagrig' else rt/'bin'/k)
 for file in ['portable','RELEASE-NOTES.md','UPGRADE.md','README.txt','check-install.py']:
  shutil.copyfile(src/'stack'/file,d/file)
 (rt/'checksums.txt').write_text(checksum({'bin/'+k:sha(rt/'bin'/k) for k in bins if k!='bdagrig'}))
 (d/'shutdown.sha256').write_text(checksum({'runtime/docker-compose.yml':sha(rt/'docker-compose.yml')}))
 (d/'cli.sha256').write_text(checksum({'bdagrig':sha(d/'bdagrig')}))
 for p in [d,*d.rglob('*')]:p.chmod(0o755 if p.is_dir() or p.name in ('portable','bdagrig') else 0o644)
 modes={}
 for line in (rt/'modes.txt').read_text().splitlines():
  if not line or line.startswith('#'):continue
  kind,mode,path=line.split(' ',2)
  assert path not in modes and not path.startswith('/') and '..' not in Path(path).parts
  modes[path]=int(mode,8)
  p=rt/path
  if kind=='D':p.mkdir(exist_ok=True,parents=True)
  assert (kind=='F' and p.is_file()) or (kind=='D' and p.is_dir()),path
  p.chmod(modes[path])
 assert set(modes)=={p.relative_to(rt).as_posix() for p in rt.rglob('*')},set(modes)^{p.relative_to(rt).as_posix() for p in rt.rglob('*')}
 assert modes['bin/blockdag-node']==0o755 and (rt/'version.txt').read_text().strip()==ver
 source_zip(d/'SOURCE.zip')
 j={'runtime_version':ver,'network':1404,'platform':'linux-amd64','release_status':'Private release candidate. Qualification scope is recorded in RELEASE-NOTES.md.','go_version':'go1.26.9','component_sha256':{k:sha(bindir/k) for k in bins},'runtime_sha256':contents(rt),'source_sha256':sha(d/'SOURCE.zip'),'recipe':'source/rebuild.sh and source/assemble.py'}
 (d/'BUILD.json').write_text(json.dumps(j,indent=2,sort_keys=True)+'\n')
 (d/'SHA256SUMS').write_text(checksum(contents(d)))
 for p in [d/'SOURCE.zip',d/'BUILD.json',d/'SHA256SUMS']:p.chmod(0o644)
 archive=Path(tmp)/(name+'.tar.gz')
 with archive.open('wb') as data,gzip.GzipFile(filename='',mode='wb',fileobj=data,mtime=0,compresslevel=3) as gz,tarfile.open(mode='w|',fileobj=gz,format=tarfile.GNU_FORMAT) as t:
  t.add(d,arcname=name,filter=pack_entry)
 h=sha(archive)
 target=out/archive.name
 if target.exists() and sha(target)!=h:raise SystemExit("Different archive already exists. Use a new output directory.")
 os.replace(archive,target)
 (out/(target.name+'.sha256')).write_text(checksum({target.name:h}))
 print(h,target.name,flush=True)
