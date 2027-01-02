#!/usr/bin/env python3
"""Writes dist/SHA256SUMS.txt (LF line endings) for Fawusk release artifacts.

Usage: update_sums.py [dist_dir] [prefix]
Without a prefix, only artifacts of the newest version group present in dist
are included (for example Fawusk-beta1*), so old releases are not accumulated.
"""
import hashlib
import os
import re
import sys
import tempfile

_VERSION_GROUP_RE = re.compile(r'^Fawusk-(?:cli-)?((?:alpha-\d+(?:\.\d+)?)|(?:beta\d+(?:\.\d+)?)|(?:rc\d+(?:\.\d+)?)|(?:\d+\.\d+))(?=[-.]|$)')
_SAFE_NAME_RE = re.compile(r'^[A-Za-z0-9._+-]+$')


def safe_artifact_name(name):
    return bool(name) and _SAFE_NAME_RE.match(name) is not None


def version_group(name):
    m = _VERSION_GROUP_RE.match(name)
    if not m:
        return None
    return 'Fawusk-' + m.group(1)


def artifact_names(out, prefix=None):
    candidates = []
    for name in os.listdir(out):
        full = os.path.join(out, name)
        if not safe_artifact_name(name):
            continue
        if os.path.islink(full) or not os.path.isfile(full):
            continue
        if not (name.endswith('.exe') or name.endswith('.tar.gz') or name.endswith('.run') or name.endswith('-linux-x64') or name.endswith('.rpm')):
            continue
        if version_group(name) is None:
            continue
        if prefix:
            pg = version_group(prefix)
            if pg is None:
                pg = version_group(prefix + '-')
            if pg is not None:
                if version_group(name) != pg:
                    continue
            elif not name.startswith(prefix):
                continue
        candidates.append(name)

    if prefix:
        return sorted(candidates)
    if not candidates:
        return []

    groups = {}
    for name in candidates:
        groups.setdefault(version_group(name), []).append(name)
    newest = max(
        groups,
        key=lambda group: max(os.path.getmtime(os.path.join(out, name)) for name in groups[group]),
    )
    return sorted(groups[newest])


def write_sums(out, prefix=None):
    names = artifact_names(out, prefix)
    if not names:
        raise SystemExit('update_sums: no release artifacts found in %s (prefix=%r)' % (out, prefix))
    lines = []
    for name in names:
        h = hashlib.sha256()
        with open(os.path.join(out, name), 'rb') as artifact:
            for chunk in iter(lambda: artifact.read(1 << 20), b''):
                h.update(chunk)
        lines.append('%s  %s\n' % (h.hexdigest(), name))
    target = os.path.join(out, 'SHA256SUMS.txt')
    if os.path.islink(target):
        raise SystemExit('update_sums: refusing symlinked SHA256SUMS.txt')
    fd, tmp = tempfile.mkstemp(prefix='.SHA256SUMS.', suffix='.tmp', dir=out)
    try:
        with os.fdopen(fd, 'w', encoding='ascii', newline='\n') as sums:
            sums.writelines(lines)
        try:
            os.chmod(tmp, 0o644)
        except OSError:
            pass
        os.replace(tmp, target)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise
    return lines


def main(argv=None):
    args = sys.argv[1:] if argv is None else argv
    out = args[0] if args else 'dist'
    prefix = args[1] if len(args) > 1 else None
    for line in write_sums(out, prefix):
        print(line.rstrip())


if __name__ == '__main__':
    main()
