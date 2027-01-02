#!/usr/bin/env python3
"""Builds the Linux portable archive and the self-extracting Linux installer.

Usage (from the repository root, works on Windows and Linux):
    python installer/build_linux.py [--binary dist/fawusk-linux-amd64] [--skip-build] [--out dist]

Outputs:
    dist/Fawusk-1.5-linux-x64.tar.gz            portable (extract and run ./fawusk)
    dist/Fawusk-1.5-linux-x64-installer.run     self-extracting installer (sh)
    dist/Fawusk-cli-1.5-linux-x64               lightweight console CLI (FAW 5 and ZIP, fast)
"""
import argparse
import hashlib
import io
import os
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), '..'))
VERSION = '1.5'
VERSION_FULL = '1.5'
BASE = 'Fawusk-%s-linux-x64' % VERSION

README = """Fawusk %(vf)s for Linux x64 (portable)
========================================

Fawusk is a lightweight archiver with native readers for FAW, ZIP, RAR (1.5-5.x),
7z, ISO 9660 (Joliet/Rock Ridge), TAR and gzip/bzip2/xz/zstd streams, selective
extraction and the static CustomAV scanner. It never starts WinRAR, 7-Zip or
other external programs.

Run
---
    ./fawusk
or double-click / run "fawusk" after adding this folder to PATH.

Fawusk starts a local web interface on 127.0.0.1 (random port, per-launch token)
and opens it in your default browser. Nothing is uploaded; the interface is
reachable only from this computer.

Options:
    ./fawusk [--no-browser] [--port N] [path]
    ./fawusk --scan-customav archive.faw [--report report.json [--report-encrypted]]
    ./fawusk --decrypt-report report.fawsec
    ./fawusk --help

Desktop entry
-------------
    ./fawusk.desktop is a template; copy it to ~/.local/share/applications and
    adjust the Exec= line to the full path of this fawusk binary, copy fawusk.png
    to ~/.local/share/icons/hicolor/256x256/apps/fawusk.png if you want a menu entry.

Installer
---------
Use Fawusk-%(v)s-linux-x64-installer.run for an automatic per-user install
(~/.local/opt/fawusk + ~/.local/bin/fawusk + menu entry + uninstaller).

Safety
------
Beta build. Test on copies of important files. CustomAV is bounded static
analysis with an EICAR-only default database, not a commercial antivirus or a
sandbox. Green means no positive indicators under the configured rules, not a
virus-free guarantee. The Linux build is read-only for external formats and
creates FAW and ZIP archives.
""" % {'v': VERSION, 'vf': VERSION_FULL}

RUN_HEADER = r'''#!/bin/sh
# Fawusk @@VERSION_FULL@@ — Linux installer (self-extracting shell archive)
# Supports: per-user install (default), --system (root), --yes, --prefix DIR,
# --uninstall, --no-color, --help. Payload: tar.gz appended below the marker.
set -eu

VERSION_NUM="@@VERSION@@"
VERSION_FULL="@@VERSION_FULL@@"
APP="Fawusk"
SELF="$0"

# ---------- colors / language ----------
if [ "${NO_COLOR:-}" = "1" ] || [ ! -t 1 ]; then USE_COLOR=0; else USE_COLOR=1; fi
for arg in "$@"; do if [ "$arg" = "--no-color" ]; then USE_COLOR=0; fi; done
if [ "$USE_COLOR" = "1" ]; then
  B="\033[1m"; DIM="\033[2m"; R="\033[0m"; BLUE="\033[38;5;39m"; CYAN="\033[38;5;75m"
  GREEN="\033[38;5;71m"; YEL="\033[38;5;221m"; RED="\033[38;5;203m"; BG="\033[48;5;25m"
else
  B=""; DIM=""; R=""; BLUE=""; CYAN=""; GREEN=""; YEL=""; RED=""; BG=""
fi
case "${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}" in
  ru*|RU*) LANG_UI=ru ;;
  *) LANG_UI=en ;;
esac
t() {
  if [ "$LANG_UI" = "ru" ]; then
    case "$1" in
      title) printf '%s' "Fawusk $VERSION_FULL — установщик для Linux" ;;
      sub) printf '%s' "Архиватор с CustomAV · Windows и Linux · без WinRAR и 7-Zip" ;;
      ask_prefix) printf '%s' "Установить Fawusk $VERSION_FULL в $2 ?" ;;
      ask_system) printf '%s' "Установить Fawusk $VERSION_FULL для всех пользователей в $2 (нужен root)?" ;;
      yesno) printf '%s' " [Y/n] " ;;
      cancelled) printf '%s' "Установка отменена." ;;
      step_extract) printf '%s' "Распаковка файлов…" ;;
      step_copy) printf '%s' "Копирование программы в $1" ;;
      step_desktop) printf '%s' "Создание ярлыка в меню приложений…" ;;
      step_icon) printf '%s' "Установка значка…" ;;
      step_shortcut) printf '%s' "Создание команды $1" ;;
      step_uninst) printf '%s' "Создание средства удаления…" ;;
      done) printf '%s' "Готово! Fawusk установлен." ;;
      run_hint) printf '%s' "Запуск:" ;;
      run_hint2) printf '%s' "  • из меню приложений: Fawusk" ;;
      run_hint3) printf '%s' "  • из терминала: fawusk  (откроет локальный интерфейс в браузере)" ;;
      path_warn) printf '%s' "Внимание: $1 не найден в PATH. Добавьте в ~/.profile: export PATH=\"$1:\$PATH\"" ;;
      uninst_hint) printf '%s' "Удалить: $1" ;;
      alpha_hint) printf '%s' "Это бета-версия: тестируйте на копиях важных файлов. CustomAV — статический анализ, не антивирус." ;;
      no_root) printf '%s' "Для --system нужны права root (sudo)." ;;
      bad_os) printf '%s' "Этот установщик предназначен для Linux x86_64." ;;
      not_arch) printf '%s' "Архитектура должна быть x86_64." ;;
      uninstalling) printf '%s' "Удаление Fawusk из $1 …" ;;
      uninst_done) printf '%s' "Fawusk удалён." ;;
      uninst_missing) printf '%s' "Установка не найдена в $1." ;;
      step_unpack) printf '%s' "Распаковка установленных файлов…" ;;
      err_tar) printf '%s' "Не удалось распаковать встроенный архив." ;;
      *) printf '%s' "$1" ;;
    esac
  else
    case "$1" in
      title) printf '%s' "Fawusk $VERSION_FULL — Linux installer" ;;
      sub) printf '%s' "Archiver with CustomAV · Windows and Linux · no WinRAR or 7-Zip" ;;
      ask_prefix) printf '%s' "Install Fawusk $VERSION_FULL to $2?" ;;
      ask_system) printf '%s' "Install Fawusk $VERSION_FULL for all users to $2 (root required)?" ;;
      yesno) printf '%s' " [Y/n] " ;;
      cancelled) printf '%s' "Installation cancelled." ;;
      step_extract) printf '%s' "Unpacking files…" ;;
      step_copy) printf '%s' "Installing program into $1" ;;
      step_desktop) printf '%s' "Creating application menu entry…" ;;
      step_icon) printf '%s' "Installing icon…" ;;
      step_shortcut) printf '%s' "Creating $1 command…" ;;
      step_uninst) printf '%s' "Creating uninstaller…" ;;
      done) printf '%s' "Done! Fawusk is installed." ;;
      run_hint) printf '%s' "Run:" ;;
      run_hint2) printf '%s' "  • from the application menu: Fawusk" ;;
      run_hint3) printf '%s' "  • from a terminal: fawusk  (opens the local interface in your browser)" ;;
      path_warn) printf '%s' "Note: $1 is not in PATH. Add to ~/.profile: export PATH=\"$1:\$PATH\"" ;;
      uninst_hint) printf '%s' "Uninstall: $1" ;;
      alpha_hint) printf '%s' "Beta build: test on copies of important files. CustomAV is static analysis, not an antivirus." ;;
      no_root) printf '%s' "--system requires root (sudo)." ;;
      bad_os) printf '%s' "This installer is for Linux x86_64." ;;
      not_arch) printf '%s' "Architecture must be x86_64." ;;
      uninstalling) printf '%s' "Removing Fawusk from $1…" ;;
      uninst_done) printf '%s' "Fawusk removed." ;;
      uninst_missing) printf '%s' "No installation found in $1." ;;
      step_unpack) printf '%s' "Removing installed files…" ;;
      err_tar) printf '%s' "Cannot unpack the embedded archive." ;;
      *) printf '%s' "$1" ;;
    esac
  fi
}
say() { printf '  %b%s%b %s\n' "$BLUE" "$1" "$R" "$2"; }
ok()  { printf '  %b✔%b %s\n' "$GREEN" "$R" "$1"; }
warn(){ printf '  %b!%b %s\n' "$YEL" "$R" "$1"; }
die() { printf '%bОшибка / Error:%b %s\n' "$RED" "$R" "$1" >&2; exit 1; }
sh_quote() {
  printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"
}
desktop_escape() {
  printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' -e 's/`/\\`/g' -e 's/\$/\\$/g' -e 's/%/%%/g'
}
install_file() {
  src="$1"; dst="$2"; mode="$3"
  d="$(dirname "$dst")"
  tmp="$(mktemp "$d/.fawusk-install.XXXXXX")" || return 1
  if cp -f "$src" "$tmp" && chmod "$mode" "$tmp" && mv -f "$tmp" "$dst"; then
    return 0
  fi
  rm -f "$tmp"
  return 1
}

banner() {
  printf '\n'
  printf '  %b%b  F  %b  %bFawusk%b %b%s%b\n' "$BG" "$B" "$R" "$B" "$R" "$CYAN" "$VERSION_FULL" "$R"
  printf '  %b%s%b\n' "$DIM" "$(t sub)" "$R"
  printf '  %b────────────────────────────────────────────────────────%b\n\n' "$DIM" "$R"
}

# ---------- options ----------
MODE="user"; ASSUME_YES=0; PREFIX=""; DO_UNINSTALL=0
for arg in "$@"; do
  case "$arg" in
    --yes|-y) ASSUME_YES=1 ;;
    --system) MODE="system" ;;
    --no-color) USE_COLOR=0 ;;
    -h|--help)
      printf 'Fawusk %s — Linux installer\n' "$VERSION_FULL"
      printf 'Usage: %s [--yes] [--system] [--prefix DIR] [--uninstall] [--no-color]\n' "$SELF"
      printf '  default       install for the current user (~/.local/opt/fawusk, ~/.local/bin/fawusk)\n'
      printf '  --system      install to /opt/fawusk with /usr/local/bin/fawusk (root)\n'
      printf '  --prefix DIR  custom installation directory\n'
      printf '  --uninstall   remove an existing installation\n'
      printf '  --yes         do not ask for confirmation\n'
      exit 0 ;;
    --prefix) MODE="prefix" ;;
    --prefix=*) MODE="prefix"; PREFIX="${arg#--prefix=}" ;;
    --uninstall) DO_UNINSTALL=1 ;;
    *) if [ "$MODE" = "prefix" ] && [ -z "$PREFIX" ]; then PREFIX="$arg"; else printf 'Unknown option: %s\n' "$arg" >&2; exit 64; fi ;;
  esac
done

if [ "$(uname -s 2>/dev/null || echo unknown)" != "Linux" ]; then die "$(t bad_os)"; fi
if [ "$(uname -m 2>/dev/null || echo unknown)" != "x86_64" ]; then die "$(t not_arch)"; fi

if [ "$MODE" = "system" ]; then
  [ "$(id -u)" = "0" ] || die "$(t no_root)"
  [ -n "$PREFIX" ] || PREFIX="/opt/fawusk"
  DATA_PREFIX="/usr/local"; DESKTOP_DIR="/usr/share/applications"; ICON_DIR="/usr/share/icons/hicolor/256x256/apps"; BIN_DIR="/usr/local/bin"
elif [ "$MODE" = "prefix" ]; then
  [ -n "$PREFIX" ] || die "--prefix requires a directory"
  case "$PREFIX" in /*) ;; *) PREFIX="$(pwd)/$PREFIX" ;; esac
  DATA_PREFIX="${XDG_DATA_HOME:-$HOME/.local}"; DESKTOP_DIR="$DATA_PREFIX/applications"; ICON_DIR="$DATA_PREFIX/icons/hicolor/256x256/apps"; BIN_DIR="$HOME/.local/bin"
else
  [ -n "$PREFIX" ] || PREFIX="$HOME/.local/opt/fawusk"
  DATA_PREFIX="${XDG_DATA_HOME:-$HOME/.local}"; DESKTOP_DIR="$DATA_PREFIX/applications"; ICON_DIR="$DATA_PREFIX/icons/hicolor/256x256/apps"; BIN_DIR="$HOME/.local/bin"
fi
while [ "${PREFIX%/}" != "$PREFIX" ]; do PREFIX="${PREFIX%/}"; done
[ -n "$PREFIX" ] || die "invalid prefix"
if [ "$(printf '%s' "$PREFIX" | LC_ALL=C tr -cd '\000-\037\177' | wc -c)" != "0" ]; then die "invalid prefix"; fi

# ---------- uninstall mode ----------
if [ "$DO_UNINSTALL" = "1" ]; then
  banner
  UNINST="$PREFIX/uninstall.sh"
  if [ ! -f "$UNINST" ] || [ -L "$UNINST" ] || [ ! -x "$UNINST" ]; then die "$(t uninst_missing) $PREFIX"; fi
  if ! grep -q -e '^# FAWUSK_UNINSTALLER_V1$' -e '^# Fawusk .* uninstaller (generated by the installer)$' "$UNINST" 2>/dev/null; then die "$(t uninst_missing) $PREFIX"; fi
  say "•" "$(t uninstalling) $PREFIX"
  FAWUSK_UNINSTALL_YES=1 sh "$UNINST"
  ok "$(t uninst_done)"
  exit 0
fi

banner

# ---------- confirmation ----------
if [ "$ASSUME_YES" != "1" ]; then
  if [ "$MODE" = "system" ]; then printf '  %b%s%b' "$B" "$(t ask_system) $PREFIX $(t yesno)" "$R"; else printf '  %b%s%b' "$B" "$(t ask_prefix) $PREFIX $(t yesno)" "$R"; fi
  ans=""; IFS= read -r ans || ans="y"
  case "$ans" in n|N|no|No|нет|Нет) printf '  %s\n' "$(t cancelled)"; exit 0 ;; esac
fi

# ---------- extract payload ----------
PAYLOAD_LINE=@@PAYLOAD_LINE@@
TMP="$(mktemp -d "${TMPDIR:-/tmp}/fawusk-install.XXXXXX" 2>/dev/null || mktemp -d)"
cleanup() { rm -rf "$TMP"; }
trap cleanup EXIT INT TERM
say "•" "$(t step_extract)"
tail -n +"$PAYLOAD_LINE" "$SELF" | tar -xzf - -C "$TMP" 2>/dev/null || die "$(t err_tar)"
[ -f "$TMP/fawusk" ] || die "$(t err_tar)"

# ---------- install ----------
if [ -L "$PREFIX" ]; then die "refusing symlink prefix"; fi
mkdir -p "$PREFIX" "$DESKTOP_DIR" "$ICON_DIR" "$BIN_DIR"
say "•" "$(t step_copy) $PREFIX"
install_file "$TMP/fawusk" "$PREFIX/fawusk" 755 || die "install failed"
if [ -f "$TMP/README.txt" ]; then install_file "$TMP/README.txt" "$PREFIX/README.txt" 644 || die "install failed"; fi

say "•" "$(t step_icon)"
install_file "$TMP/fawusk.png" "$ICON_DIR/fawusk.png" 644 || die "install failed"

say "•" "$(t step_desktop)"
DESKTOP_TMP="$(mktemp "$DESKTOP_DIR/.fawusk-desktop.XXXXXX")" || die "mktemp failed"
EXEC_ESCAPED="$(desktop_escape "$PREFIX/fawusk")"
cat > "$DESKTOP_TMP" <<EOF
[Desktop Entry]
Type=Application
Name=Fawusk
GenericName=Archiver
Comment=Archiver with CustomAV: FAW, ZIP, RAR, 7z, ISO, TAR and compressed streams
Exec="$EXEC_ESCAPED" %f
Icon=fawusk
Terminal=false
Categories=Archiver;Utility;
StartupNotify=true
MimeType=application/x-faw-archive;
EOF
chmod 644 "$DESKTOP_TMP"
mv -f "$DESKTOP_TMP" "$DESKTOP_DIR/fawusk.desktop"

# Optional desktop shortcut when a desktop folder exists.
DESKTOP_LINK=""
DESK_DIR=""
if command -v xdg-user-dir >/dev/null 2>&1; then
  DESK_DIR="$(xdg-user-dir DESKTOP 2>/dev/null || true)"
fi
if [ -z "$DESK_DIR" ] && [ -d "$HOME/Desktop" ]; then DESK_DIR="$HOME/Desktop"; fi
if [ -n "$DESK_DIR" ] && [ -d "$DESK_DIR" ] && [ "$DESK_DIR" != "$HOME" ]; then
  if install_file "$DESKTOP_DIR/fawusk.desktop" "$DESK_DIR/Fawusk.desktop" 755 2>/dev/null; then
    if command -v gio >/dev/null 2>&1; then gio set "$DESK_DIR/Fawusk.desktop" metadata::trusted true >/dev/null 2>&1 || true; fi
    DESKTOP_LINK="$DESK_DIR/Fawusk.desktop"
  fi
fi

say "•" "$(t step_shortcut) $BIN_DIR/fawusk"
ln -sf "$PREFIX/fawusk" "$BIN_DIR/fawusk"

say "•" "$(t step_uninst)"
Q_DESKTOP_LINK="$(sh_quote "$DESKTOP_LINK")"
Q_PREFIX="$(sh_quote "$PREFIX")"
Q_DESKTOP_FILE="$(sh_quote "$DESKTOP_DIR/fawusk.desktop")"
Q_ICON_FILE="$(sh_quote "$ICON_DIR/fawusk.png")"
Q_LINK="$(sh_quote "$BIN_DIR/fawusk")"
Q_ICON_DIR="$(sh_quote "${ICON_DIR%/256x256/apps}")"
UNINST_TMP="$(mktemp "$PREFIX/.fawusk-uninstall.XXXXXX")" || die "mktemp failed"
cat > "$UNINST_TMP" <<EOF
#!/bin/sh
# Fawusk $VERSION_FULL uninstaller (generated by the installer)
# FAWUSK_UNINSTALLER_V1
set -eu
PREFIX=$Q_PREFIX
DESKTOP_FILE=$Q_DESKTOP_FILE
ICON_FILE=$Q_ICON_FILE
LINK=$Q_LINK
ICON_DIR=$Q_ICON_DIR
DESKTOP_LINK=$Q_DESKTOP_LINK
ASK=1
[ "\${FAWUSK_UNINSTALL_YES:-0}" = "1" ] && ASK=0
if [ "\$ASK" = "1" ]; then
  printf 'Удалить Fawusk ($VERSION_FULL) из %s? / Remove Fawusk from %s? [Y/n] ' "\$PREFIX" "\$PREFIX"
  read ans || ans=y
  case "\$ans" in n|N|no|No|нет|Нет) echo "Отменено / Cancelled"; exit 0 ;; esac
fi
rm -f "\$PREFIX/fawusk" "\$PREFIX/README.txt" "\$PREFIX/uninstall.sh"
rmdir "\$PREFIX" 2>/dev/null || true
rm -f "\$DESKTOP_FILE" "\$ICON_FILE"
if [ -n "\$DESKTOP_LINK" ]; then rm -f "\$DESKTOP_LINK"; fi
if [ -L "\$LINK" ] && [ "\$(readlink "\$LINK")" = "\$PREFIX/fawusk" ]; then rm -f "\$LINK"; fi
command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "\$(dirname "\$DESKTOP_FILE")" >/dev/null 2>&1 || true
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t "\$ICON_DIR" >/dev/null 2>&1 || true
echo "Fawusk удалён / removed."
EOF
chmod 755 "$UNINST_TMP"
mv -f "$UNINST_TMP" "$PREFIX/uninstall.sh"

command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$DESKTOP_DIR" >/dev/null 2>&1 || true
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -q -t "${ICON_DIR%/256x256/apps}" >/dev/null 2>&1 || true

printf '\n'
printf '  %b%b✔ %s%b\n\n' "$GREEN" "$B" "$(t done)" "$R"
printf '  %b%s%b\n' "$B" "$(t run_hint)" "$R"
printf '%s\n' "$(t run_hint2)"
printf '%s\n' "$(t run_hint3)"
printf '  %b%s%b\n' "$DIM" "$(t uninst_hint) $PREFIX/uninstall.sh" "$R"
case ":$PATH:" in *":$BIN_DIR:"*) ;; *) printf '\n'; warn "$(t path_warn) $BIN_DIR" ;; esac
printf '\n  %b%s%b\n\n' "$DIM" "$(t alpha_hint)" "$R"
exit 0
__FAWUSK_PAYLOAD_BELOW__
'''


def desktop_file():
    return "[Desktop Entry]\nType=Application\nName=Fawusk\nGenericName=Archiver\nComment=Archiver with CustomAV: FAW, ZIP, RAR, 7z, ISO, TAR and compressed streams\nExec=fawusk %f\nIcon=fawusk\nTerminal=false\nCategories=Archiver;Utility;\nStartupNotify=true\nMimeType=application/x-faw-archive;\n"


def build_linux_binary(out_path):
    env = dict(os.environ)
    env.update({'GOOS': 'linux', 'GOARCH': 'amd64', 'CGO_ENABLED': '0'})
    subprocess.run(['go', 'build', '-trimpath', '-ldflags=-s -w', '-o', out_path, './cmd/fawusk'], cwd=ROOT, env=env, check=True)


def build_linux_cli(out_path):
    env = dict(os.environ)
    env.update({'GOOS': 'linux', 'GOARCH': 'amd64', 'CGO_ENABLED': '0'})
    subprocess.run(['go', 'build', '-trimpath', '-ldflags=-s -w', '-o', out_path, './cmd/fawusk-cli'], cwd=ROOT, env=env, check=True)


def make_tar(stage, entries):
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode='w:gz', compresslevel=9) as tf:
        for name, path in entries:
            ti = tf.gettarinfo(path, arcname=name)
            ti.uid = 0
            ti.gid = 0
            ti.uname = 'root'
            ti.gname = 'root'
            ti.mtime = 1797000000
            if ti.isdir():
                ti.mode = 0o755
                tf.addfile(ti)
            else:
                os.chmod(path, 0o755 if os.path.basename(name) == 'fawusk' else 0o644)
                ti.mode = 0o755 if os.path.basename(name) == 'fawusk' else 0o644
                with open(path, 'rb') as f:
                    tf.addfile(ti, f)
    return buf.getvalue()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--binary', default='')
    ap.add_argument('--skip-build', action='store_true')
    ap.add_argument('--out', default=os.path.join(ROOT, 'dist'))
    args = ap.parse_args()
    out_dir = os.path.abspath(args.out)
    os.makedirs(out_dir, exist_ok=True)
    tmp = tempfile.mkdtemp(prefix='fawusk-linux-')
    try:
        src_bin = args.binary
        if not src_bin:
            src_bin = os.path.join(tmp, 'fawusk')
            if not args.skip_build:
                build_linux_binary(src_bin)
            else:
                raise SystemExit('--skip-build requires --binary')
        if not os.path.exists(src_bin):
            raise SystemExit('linux binary not found: ' + src_bin)

        stage = os.path.join(tmp, BASE)
        os.makedirs(stage)
        shutil.copyfile(src_bin, os.path.join(stage, 'fawusk'))
        os.chmod(os.path.join(stage, 'fawusk'), 0o755)
        shutil.copyfile(os.path.join(ROOT, 'winres', 'icon.png'), os.path.join(stage, 'fawusk.png'))
        with open(os.path.join(stage, 'fawusk.desktop'), 'w', encoding='utf-8', newline='\n') as f:
            f.write(desktop_file())
        with open(os.path.join(stage, 'README.txt'), 'w', encoding='utf-8', newline='\n') as f:
            f.write(README)

        # portable tar.gz (top-level directory)
        portable = os.path.join(out_dir, BASE + '.tar.gz')
        entries = [(BASE, stage)]
        for fn in sorted(os.listdir(stage)):
            entries.append((BASE + '/' + fn, os.path.join(stage, fn)))
        data = make_tar(stage, entries)
        with open(portable, 'wb') as f:
            f.write(data)
        print('portable:', portable, len(data), 'bytes')

        # self-extracting installer: header + payload tar.gz of stage contents (fawusk, README.txt, fawusk.png)
        payload_stage = os.path.join(tmp, 'payload')
        os.makedirs(payload_stage)
        for fn in ('fawusk', 'fawusk.png', 'README.txt'):
            shutil.copyfile(os.path.join(stage, fn), os.path.join(payload_stage, fn))
        os.chmod(os.path.join(payload_stage, 'fawusk'), 0o755)
        payload = make_tar(payload_stage, [(fn, os.path.join(payload_stage, fn)) for fn in ('fawusk', 'README.txt', 'fawusk.png')])
        header = RUN_HEADER.replace('@@VERSION@@', VERSION).replace('@@VERSION_FULL@@', VERSION_FULL)
        marker = '__FAWUSK_PAYLOAD_BELOW__'
        before, after = header.split(marker, 1)
        # payload starts on the line right after the marker line (after == "\n")
        assert after == '\n', repr(after[:20])
        payload_line = before.count('\n') + 2
        header = before + marker + after
        header = header.replace('@@PAYLOAD_LINE@@', str(payload_line))
        # sanity: line number of the first payload byte
        lines = header.encode('utf-8').split(b'\n')
        assert len(lines) - 1 == payload_line - 1, (len(lines), payload_line)
        installer = os.path.join(out_dir, BASE + '-installer.run')
        with open(installer, 'wb') as f:
            f.write(header.encode('utf-8'))
            f.write(payload)
        os.chmod(installer, 0o755)
        print('installer:', installer, os.path.getsize(installer), 'bytes')

        cli_out = os.path.join(out_dir, 'Fawusk-cli-%s-linux-x64' % VERSION)
        if not args.skip_build:
            build_linux_cli(cli_out)
            os.chmod(cli_out, 0o755)
            print('cli:', cli_out, os.path.getsize(cli_out), 'bytes')
        rpm_out = os.path.join(out_dir, 'Fawusk-%s-linux-x64.rpm' % VERSION)
        subprocess.run([
            sys.executable, os.path.join(ROOT, 'installer', 'build_rpm.py'),
            rpm_out, VERSION, VERSION_FULL,
            os.path.join(stage, 'fawusk'), cli_out,
            os.path.join(stage, 'fawusk.png'),
            os.path.join(stage, 'README.txt'),
            os.path.join(ROOT, 'LICENSE'),
        ], cwd=ROOT, check=True)
        print('RPM: %s (%d bytes)' % (rpm_out, os.path.getsize(rpm_out)))
    finally:
        shutil.rmtree(tmp, ignore_errors=True)
    return out_dir


if __name__ == '__main__':
    built_out_dir = main()
    # Keep SHA256SUMS.txt in sync with all release artifacts (Windows exe/setup
    # and both Linux files), not just the Windows ones written by build.ps1.
    subprocess.run(
        [
            sys.executable,
            os.path.join(ROOT, 'installer', 'update_sums.py'),
            built_out_dir,
            'Fawusk-1.5',
        ],
        cwd=ROOT,
        check=True,
    )
