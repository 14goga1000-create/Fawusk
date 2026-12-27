#!/usr/bin/env python3
"""Writes dist/SHA256SUMS.txt (LF line endings) for Fawusk release artifacts.

Usage: update_sums.py [dist_dir] [prefix]
Without a prefix, only artifacts of the newest version group present in dist
are included (for example Fawusk-beta1*), so old releases are not accumulated.
"""
import hashlib
import os
import sys

out = sys.argv[1] if len(sys.argv) > 1 else 'dist'
prefix = sys.argv[2] if len(sys.argv) > 2 else None


def version_group(name):
    if name.startswith('Fawusk-beta') and not name.startswith('Fawusk-beta-'):
        return 'Fawusk-' + name.split('-')[1].split('.')[0]
    if name.startswith('Fawusk-alpha-'):
        return 'Fawusk-' + '-'.join(name.split('-')[:3])
    return None


candidates = []
for f in os.listdir(out):
    full = os.path.join(out, f)
    if not os.path.isfile(full):
        continue
    if not (f.endswith('.exe') or f.endswith('.tar.gz') or f.endswith('.run')):
        continue
    if not (f.startswith('Fawusk-alpha-') or f.startswith('Fawusk-beta')):
        continue
    if prefix and not f.startswith(prefix):
        continue
    candidates.append(f)

if prefix:
    names = sorted(candidates)
elif candidates:
    groups = {}
    for f in candidates:
        g = version_group(f)
        groups.setdefault(g, []).append(f)
    newest = max(groups, key=lambda g: max(os.path.getmtime(os.path.join(out, f)) for f in groups[g]))
    names = sorted(groups[newest])
else:
    names = []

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
