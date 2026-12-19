#!/usr/bin/env python3
"""Writes dist/SHA256SUMS.txt (LF line endings) for Fawusk release artifacts."""
import hashlib
import os
import sys

out = sys.argv[1] if len(sys.argv) > 1 else 'dist'
names = sorted(f for f in os.listdir(out)
               if f.startswith('Fawusk-alpha-') and (f.endswith('.exe') or f.endswith('.tar.gz') or f.endswith('.run')))
lines = []
for n in names:
    h = hashlib.sha256()
    with open(os.path.join(out, n), 'rb') as f:
        for chunk in iter(lambda: f.read(1 << 20), b''):
            h.update(chunk)
    lines.append('%s  %s\n' % (h.hexdigest(), n))
with open(os.path.join(out, 'SHA256SUMS.txt'), 'w', encoding='ascii', newline='\n') as f:
    f.writelines(lines)
for l in lines:
    print(l.rstrip())
