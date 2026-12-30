"""Bundle only known sources, license files and the two x64 builds."""
import gzip
import io
from pathlib import Path
import tarfile
import zipfile

root = Path(__file__).resolve().parent
dist = root / 'dist'
source = ['go.mod','go.sum','build.sh','package.py','LICENSE','THIRD-PARTY.txt',
          'README.md','CHANGELOG.md','UPSTREAM.md','gpu/public.wgsl',
          'gpu/x25519.js','gpu/generate.cjs']
for sub in ['.', 'keygen', 'gpu']:
    source += sorted(f.relative_to(root).as_posix() for f in (root/sub).glob('*.go'))
shared = {f:(root/f).read_bytes() for f in ['README.md','LICENSE','THIRD-PARTY.txt']}
shared.update({'src/'+f:(root/f).read_bytes() for f in source})

with zipfile.ZipFile(dist/'wg-vanity-hybrid-windows-x64.zip','w') as archive:
    for name, body in {'wg-vanity-hybrid.exe': (dist/'wg-vanity-hybrid.exe').read_bytes(), **shared}.items():
        info = zipfile.ZipInfo(name)
        info.external_attr = 0o100644 << 16
        archive.writestr(info,body,compress_type=zipfile.ZIP_DEFLATED)

with (dist/'wg-vanity-hybrid-linux-x64.tar.gz').open('wb') as dst:
    with gzip.GzipFile(fileobj=dst,filename='',mode='wb',mtime=0) as compressed:
        with tarfile.open(fileobj=compressed,mode='w') as archive:
            for name,body in {'wg-vanity-hybrid': (dist/'wg-vanity-hybrid').read_bytes(), **shared}.items():
                info = tarfile.TarInfo(name)
                info.size = len(body)
                info.mode = 0o755 if name == 'wg-vanity-hybrid' else 0o644
                archive.addfile(info,io.BytesIO(body))
