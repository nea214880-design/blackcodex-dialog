#!/usr/bin/env python3
"""Materialize only reviewed Linux/x64 npm inputs, then npm ci OFFLINE in a disposable cache.

This bounds exposure to npm 11's bundled node-tar; it does not patch npm globally or
support untrusted changes to the lock/manifest. No install hooks or user registry auth.
"""
import base64
import hashlib
import io
import json
import os
from pathlib import Path
import platform
import subprocess
import tarfile
import tempfile
import urllib.parse
import urllib.request

PAIRS = {
    # SHA-256(package.json), SHA-256(package-lock.json); both files are already in cwd.
    ('eef7e04bda28ecc68e0e075e668138faeeff7e1cbaf112623229161706ce00b2', 'ce2a34bee915fbefd7947fcf053477ba25d682dfd97dc6686977258d7bb6661e'),
    ('712ecf44840719255571e5dd7a3701fd8115cdb0a4b5300d709acb2d9fd94030', '9fd00a03f13ee42126e35e76792399eeb2d15946cf295ad4f7d7a3ba57a1cf30'),
    ('2afdd235bbc378dcefaf2bbfe9eadb90e20ef67055fcfee9cc43b8511085f242', 'db627badbe4c8ee2ef78401a018646f61fbe9e5320b0baac340a11a0a4dffc9b'),
}
LIMIT = 16 * 1024 * 1024

def require(test, why):
    if not test:
        raise SystemExit(why)

def main():
    require(platform.system() == 'Linux' and platform.machine() == 'x86_64', 'Only reviewed Linux/x64 build hosts supported.')
    lock = Path('package-lock.json').read_bytes()
    require((hashlib.sha256(Path('package.json').read_bytes()).hexdigest(), hashlib.sha256(lock).hexdigest()) in PAIRS,
            'Unreviewed npm inputs: reconsider toolchain advisories before changing pins.')
    require(not Path('.npmrc').exists(), 'Unexpected project .npmrc')
    require(subprocess.check_output(['node', '--version'], text=True).strip() == 'v24.24.0' and
            subprocess.check_output(['npm', '--version'], text=True).strip() == '11.21.3', 'Unexpected Node/npm version')
    read_cache = os.getenv('DIALOG_NPM_CACHE_READ')
    opener = urllib.request.build_opener()
    downloaded = 0
    archives = 0
    with tempfile.TemporaryDirectory(prefix='dialog-npm-locked-') as tmp:
        for path, e in json.loads(lock)['packages'].items():
            if not path or ('linux' not in e.get('os', ['linux'])) or ('x64' not in e.get('cpu', ['x64'])):
                continue
            url = e['resolved']
            parts = urllib.parse.urlsplit(url)
            require(parts.scheme == 'https' and parts.netloc == 'registry.npmjs.org' and not parts.query and not parts.fragment and parts.path.endswith('.tgz'), 'Unexpected tarball origin')
            algo, digest = e['integrity'].split('-', 1)
            require(algo == 'sha512', 'Expected SHA-512 SRI')
            sha = base64.b64decode(digest, validate=True).hex()
            require(len(sha) == 128, 'Malformed integrity digest')
            rel = Path('_cacache/content-v2/sha512') / sha[:2] / sha[2:4] / sha[4:]
            cached = Path(read_cache) / rel if read_cache else None
            if cached and cached.is_file():
                with cached.open('rb') as f:
                    data = f.read(LIMIT + 1)
            else:
                require(os.environ.get('DIALOG_NPM_FETCH', '1') != '0', 'Offline prefetch requested; reviewed package missing from read-only input cache')
                with opener.open(url, timeout=60) as f:
                    require(f.geturl() == url, 'Unexpected registry redirect')
                    data = f.read(LIMIT + 1)
                downloaded += 1
            require(len(data) <= LIMIT and hashlib.sha512(data).hexdigest() == sha, 'Package integrity mismatch')
            # Only known archives of simple USTAR files/dirs. No links, special files, PAX, path aliases.
            seen = set()
            size = 0
            with tarfile.open(fileobj=io.BytesIO(data), mode='r:gz') as t:
                for m in t:
                    n = m.name
                    size += m.size
                    require(m.type in (tarfile.REGTYPE, tarfile.DIRTYPE) and not m.pax_headers and not m.linkname and
                            len(n) <= 128 and all(c.isprintable() for c in n) and not set(n).intersection('\\:') and
                            all(s not in ('', '.', '..') for s in n.split('/')) and n not in seen and
                            len(seen) < 5000 and size <= 48 * 1024 * 1024, 'Archive violates reviewed extraction profile')
                    seen.add(n)
            require(seen, 'Empty package')
            target = Path(tmp) / rel
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
            archives += 1
        print(f'Validated {archives} immutable SHA-512 package archives ({downloaded} fetched, other reads local); npm ci offline.', flush=True)
        subprocess.run(['npm', 'ci', '--offline', '--ignore-scripts', '--no-audit', '--fund=false',
                        '--cache', tmp, '--update-notifier=false'], check=True)

if __name__ == '__main__':
    main()
