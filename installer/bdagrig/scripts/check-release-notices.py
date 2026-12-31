"""Verify the Linux CLI build and compare its notice texts to the actual modules."""
import json
from pathlib import Path
import subprocess
import sys


def require(ok, reason):
    if not ok:
        raise ValueError(reason)


def check(binary, arch, revision):
    root = Path(__file__).resolve().parents[1]
    data = json.loads(subprocess.check_output(['go','version','-m','-json',binary]))
    settings = {s['Key']:s['Value'] for s in data['Settings']}
    require(data['GoVersion']=='go1.26.9' and data['Path']=='bdag.community/bdagrig/cmd/bdagrig', 'CLI version')
    require(arch in ('amd64','arm64') and settings['GOOS']=='linux' and settings['GOARCH']==arch, 'CLI CPU')
    require(settings['vcs.revision']==revision and settings['vcs.modified']=='false', 'CLI Git revision')
    require(settings['CGO_ENABLED']=='0','unexpected native linkage')
    deps = {'github.com/spf13/cobra':('v1.10.2','LICENSE.txt'),
            'github.com/spf13/pflag':('v1.0.9','LICENSE')}
    require(set(m['Path'] for m in data['Deps'])==set(deps), 'CLI dependency set changed')
    sums = set((root/'go.sum').read_text().splitlines())
    go = Path(subprocess.check_output(['go','env','GOROOT'], text=True).strip())
    cache = Path(subprocess.check_output(['go','env','GOMODCACHE'], text=True).strip())
    texts = {'go1.26.9/'+name:go/name for name in ('LICENSE','PATENTS')}
    for mod in data['Deps']:
        name = mod['Path']
        version, notice = deps[name]
        require('Replace' not in mod and mod['Version']==version and
                f"{name} {version} {mod['Sum']}" in sums, 'CLI module identity')
        texts[name.split('/')[-1]+'@'+version+'/'+notice] = cache/(name+'@'+version)/notice
    folder = root/'LICENSES'
    require({p.relative_to(folder).as_posix() for p in folder.rglob('*') if p.is_file()}==set(texts),
            'CLI notice inventory')
    contents = (root/'THIRD_PARTY_NOTICES.md').read_text()
    for name, original in texts.items():
        require((folder/name).read_bytes()==original.read_bytes(), 'CLI notice mismatch '+name)
        require('(LICENSES/'+name+')' in contents, 'missing CLI notice link '+name)


if __name__=='__main__':
    check(*sys.argv[1:])
