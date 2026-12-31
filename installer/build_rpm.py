#!/usr/bin/env python3
"""Build a small unsigned RPM package for Fawusk (pure Python, no rpmbuild)."""
import gzip
import hashlib
import io
import os
import struct
import sys
import time

HEADER_MAGIC = b"\x8e\xad\xe8\x01\x00\x00\x00\x00"
LEAD_MAGIC = b"\xed\xab\xee\xdb"
MTIME = 1797000000


def _pad(data, align):
    while len(data) % align:
        data.append(0)


def make_header(entries, region_tag=None):
    entries = sorted(entries, key=lambda e: e[0])
    store = bytearray()
    index = []
    for tag, typ, value in entries:
        if typ in (6,):
            raw = value.encode("utf-8") + b"\0"
            count = 1
        elif typ == 9:
            raw = value.encode("utf-8") + b"\0"
            count = 1
        elif typ == 8:
            raw = b"".join(v.encode("utf-8") + b"\0" for v in value)
            count = len(value)
        elif typ == 7:
            raw = bytes(value)
            count = len(raw)
        elif typ == 4:
            raw = b"".join(struct.pack(">I", v & 0xFFFFFFFF) for v in value)
            count = len(value)
        elif typ == 5:
            raw = b"".join(struct.pack(">Q", v & 0xFFFFFFFFFFFFFFFF) for v in value)
            count = len(value)
        elif typ == 3:
            raw = b"".join(struct.pack(">H", v & 0xFFFF) for v in value)
            count = len(value)
        elif typ == 2:
            raw = bytes(v & 0xFF for v in value)
            count = len(value)
        else:
            raise ValueError("unsupported header type %d" % typ)
        align = {3: 2, 4: 4, 5: 8}.get(typ, 1)
        _pad(store, align)
        offset = len(store)
        store.extend(raw)
        index.append((tag, typ, offset, count))
    if region_tag is not None:
        _pad(store, 4)
        trailer_off = len(store)
        nindex = len(index) + 1
        store.extend(struct.pack(">IIiI", region_tag, 7, -(nindex * 16), 16))
        index.append((region_tag, 7, trailer_off, 16))
        index.sort(key=lambda e: e[0])
    out = bytearray(HEADER_MAGIC)
    out += struct.pack(">II", len(index), len(store))
    for tag, typ, offset, count in index:
        out += struct.pack(">IIII", tag, typ, offset, count)
    out += store
    return bytes(out)


def make_cpio(files):
    out = bytearray()
    ino = 1
    for path, kind, mode, data, mtime in files:
        rel = path.lstrip("/")
        if kind == "dir":
            name = "./" + (rel if rel.endswith("/") else rel + "/")
            data = b""
            mode = 0o040755
            nlink = 2
        else:
            name = "./" + rel
            mode = 0o100755 if (mode & 0o111) else 0o100644
            nlink = 1
        name_b = name.encode("utf-8") + b"\0"
        hdr = ("070701"
               + "%08x" % ino
               + "%08x" % mode
               + "%08x" % 0
               + "%08x" % 0
               + "%08x" % nlink
               + "%08x" % (mtime & 0xFFFFFFFF)
               + "%08x" % len(data)
               + "%08x" % 0
               + "%08x" % 0
               + "%08x" % 0
               + "%08x" % 0
               + "%08x" % len(name_b)
               + "%08x" % 0)
        out += hdr.encode("ascii")
        out += name_b
        _pad(out, 4)
        out += data
        _pad(out, 4)
        ino += 1
    trailer = b"TRAILER!!!\x00"
    fields = [0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, len(trailer), 0]
    out += ("070701" + "".join("%08x" % v for v in fields)).encode("ascii")
    out += trailer
    _pad(out, 4)
    return bytes(out)


def gzip_bytes(data):
    try:
        return gzip.compress(data, compresslevel=9, mtime=0)
    except TypeError:
        buf = io.BytesIO()
        with gzip.GzipFile(fileobj=buf, mode="wb", compresslevel=9, mtime=0) as gz:
            gz.write(data)
        return buf.getvalue()


def build_rpm(out_path, version, version_full, binary_path, cli_path, icon_path,
              readme_path, desktop_text, license_path=None):
    with open(binary_path, "rb") as f:
        fawusk_bin = f.read()
    cli_bin = b""
    if cli_path and os.path.isfile(cli_path):
        with open(cli_path, "rb") as f:
            cli_bin = f.read()
    with open(icon_path, "rb") as f:
        icon = f.read()
    with open(readme_path, "rb") as f:
        readme = f.read()
    license_data = b""
    if license_path and os.path.isfile(license_path):
        with open(license_path, "rb") as f:
            license_data = f.read()

    entries = [
        ("/usr", "dir", 0o040755, b"", MTIME),
        ("/usr/bin", "dir", 0o040755, b"", MTIME),
        ("/usr/bin/fawusk", "file", 0o100755, fawusk_bin, MTIME),
    ]
    if cli_bin:
        entries.append(("/usr/bin/fawusk-cli", "file", 0o100755, cli_bin, MTIME))
    entries += [
        ("/usr/share", "dir", 0o040755, b"", MTIME),
        ("/usr/share/applications", "dir", 0o040755, b"", MTIME),
        ("/usr/share/applications/fawusk.desktop", "file", 0o100644, desktop_text.encode("utf-8"), MTIME),
        ("/usr/share/icons", "dir", 0o040755, b"", MTIME),
        ("/usr/share/icons/hicolor", "dir", 0o040755, b"", MTIME),
        ("/usr/share/icons/hicolor/256x256", "dir", 0o040755, b"", MTIME),
        ("/usr/share/icons/hicolor/256x256/apps", "dir", 0o040755, b"", MTIME),
        ("/usr/share/icons/hicolor/256x256/apps/fawusk.png", "file", 0o100644, icon, MTIME),
        ("/usr/share/doc", "dir", 0o040755, b"", MTIME),
        ("/usr/share/doc/fawusk", "dir", 0o040755, b"", MTIME),
        ("/usr/share/doc/fawusk/README.txt", "file", 0o100644, readme, MTIME),
    ]
    if license_data:
        entries.append(("/usr/share/doc/fawusk/LICENSE", "file", 0o100644, license_data, MTIME))

    cpio = make_cpio(entries)
    payload = gzip_bytes(cpio)

    file_sizes = []
    file_modes = []
    file_mtimes = []
    file_digests = []
    file_linktos = []
    file_flags = []
    file_users = []
    file_groups = []
    file_devices = []
    file_inodes = []
    dir_indexes = []
    base_names = []
    dir_names = []
    dir_map = {}
    total_size = 0
    for i, (path, kind, mode, data, mtime) in enumerate(entries):
        if kind == "dir":
            mode = 0o040755
            data = b""
        else:
            mode = 0o100755 if (mode & 0o111) else 0o100644
        dname, bname = path.rsplit("/", 1)
        dname = dname + "/"
        if dname not in dir_map:
            dir_map[dname] = len(dir_names)
            dir_names.append(dname)
        dir_indexes.append(dir_map[dname])
        base_names.append(bname)
        file_sizes.append(len(data))
        total_size += len(data)
        file_modes.append(mode)
        file_mtimes.append(mtime)
        file_digests.append("" if kind == "dir" else hashlib.sha256(data).hexdigest())
        file_linktos.append("")
        file_flags.append(0)
        file_users.append("root")
        file_groups.append("root")
        file_devices.append(1)
        file_inodes.append(i + 1)

    desc = ("Fawusk %s (%s) - Russian archiver with FAW 5, ZIP, own engine, "
            "lightweight CLI and web UI." % (version_full, version))
    main_entries = [
        (100, 8, ["C"]),
        (1000, 6, "fawusk"),
        (1001, 6, version),
        (1002, 6, "1"),
        (1004, 9, "Fawusk archiver"),
        (1005, 9, desc),
        (1006, 4, [MTIME]),
        (1007, 6, "fawusk"),
        (1009, 4, [total_size]),
        (1011, 6, "Fawusk"),
        (1014, 6, "MIT"),
        (1016, 9, "Applications/Archiving"),
        (1020, 6, "https://github.com/14goga1000-create/Fawusk"),
        (1021, 6, "linux"),
        (1022, 6, "x86_64"),
        (5011, 4, [8]),
        (1028, 4, file_sizes),
        (1030, 3, file_modes),
        (1033, 3, [0] * len(entries)),
        (1034, 4, file_mtimes),
        (1035, 8, file_digests),
        (1036, 8, file_linktos),
        (1037, 4, file_flags),
        (1039, 8, file_users),
        (1040, 8, file_groups),
        (1044, 6, "fawusk-%s-1.src.rpm" % version),
        (1047, 8, ["fawusk"]),
        (1113, 8, ["%s-1" % version]),
        (1095, 4, file_devices),
        (1096, 4, file_inodes),
        (1116, 4, dir_indexes),
        (1117, 8, base_names),
        (1118, 8, dir_names),
        (1124, 6, "cpio"),
        (1125, 6, "gzip"),
        (1126, 6, "9"),
    ]
    main_header = make_header(main_entries, 63)

    import hashlib as _h
    digest_data = main_header + payload
    sig_entries = [
        (269, 6, _h.sha1(digest_data).hexdigest()),
        (273, 6, _h.sha256(digest_data).hexdigest()),
        (1000, 4, [len(main_header) + len(payload)]),
        (1004, 7, _h.md5(digest_data).digest()),
        (1007, 4, [len(cpio)]),
    ]
    sig_header = make_header(sig_entries, 62)

    name = "fawusk"
    lead = struct.pack(
        ">4sBBhh66shh16s",
        LEAD_MAGIC, 3, 0, 0, 1, name.encode("ascii")[:65], 1, 5, b"\0" * 16,
    )
    pkg = bytearray(lead)
    pkg += sig_header
    while (len(pkg)) % 8:
        pkg.append(0)
    pkg += main_header
    pkg += payload

    os.makedirs(os.path.dirname(os.path.abspath(out_path)), exist_ok=True)
    with open(out_path, "wb") as f:
        f.write(pkg)
    return len(pkg)


def _cli():
    if len(sys.argv) < 8:
        print("usage: build_rpm.py out.rpm version version_full binary cli icon readme [license]")
        return 2
    out, version, version_full, binary, cli, icon, readme = sys.argv[1:8]
    license_path = sys.argv[8] if len(sys.argv) > 8 else None
    desktop = ("[Desktop Entry]\n"
               "Type=Application\n"
               "Name=Fawusk\n"
               "Comment=Archiver powered by own engine\n"
               "Exec=fawusk %f\n"
               "Icon=fawusk\n"
               "Terminal=false\n"
               "Categories=Archiver;Utility;\n"
               "MimeType=application/x-faw-archive;\n")
    copy = ("Fawusk %s\n"
            "Install with: dnf install ./%s\n" %
            (version_full, os.path.basename(out)))
    tmp_readme = None
    readme_path = readme
    license_path_use = license_path
    size = build_rpm(out, version, version_full, binary, cli, icon, readme_path,
                     desktop, license_path_use)
    print("Built %s (%d bytes)" % (out, size))
    return 0


if __name__ == "__main__":
    sys.exit(_cli())
