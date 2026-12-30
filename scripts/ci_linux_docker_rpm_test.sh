#!/usr/bin/env bash
# Runs the Fawusk RPM install / CLI / reinstall / remove integration test in Docker.
#
# Environment:
#   RPM_TEST_IMAGE   RPM-based Docker image (default: almalinux:9).
#                    Red OS is not publicly available on Docker Hub, so almalinux:9 is
#                    the documented RPM-based stand-in; override via workflow_dispatch input.
#
# Usage: scripts/ci_linux_docker_rpm_test.sh [offline-repo/redos]
set -euo pipefail

REPO_DIR="${1:-offline-repo/redos}"
IMAGE="${RPM_TEST_IMAGE:-almalinux:9}"

fail() {
  echo "ci_linux_docker_rpm_test: $*" >&2
  exit 1
}

[ -d "$REPO_DIR" ] || fail "offline repo directory not found: $REPO_DIR"
[ -f "$REPO_DIR/fawusk.repo" ] || fail "missing $REPO_DIR/fawusk.repo"
[ -d "$REPO_DIR/repodata" ] || fail "missing $REPO_DIR/repodata"
command -v docker >/dev/null 2>&1 || fail "docker is not installed"
docker info >/dev/null 2>&1 || fail "Docker daemon is not available"

REPO_ABS="$(cd "$REPO_DIR" && pwd)"
WORK="$(mktemp -d)"
CONTAINER_NAME="fawusk-rpm-test-$$"
cleanup() {
  docker rm -f "$CONTAINER_NAME" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

cat > "$WORK/in-container.sh" <<'EOS'
#!/usr/bin/env bash
set -euo pipefail

REPO="/opt/fawusk-repo"
echo "== Container OS =="
grep -E '^(PRETTY_NAME|VERSION_ID)=' /etc/os-release || true

test -f "$REPO/fawusk.repo" || { echo "fawusk.repo missing in $REPO"; exit 1; }
cp "$REPO/fawusk.repo" /etc/yum.repos.d/fawusk.repo
if grep -Eq '^[[:space:]]*gpgcheck=1([[:space:]]|$)' "$REPO/fawusk.repo"; then
  echo "Repository mode: GPG-checked (signed RPM)"
  test -f "$REPO/RPM-GPG-KEY-fawusk" || { echo "gpgcheck=1 but RPM-GPG-KEY-fawusk is missing"; exit 1; }
  rpm --import "$REPO/RPM-GPG-KEY-fawusk"
else
  echo "Repository mode: unsigned RC1 test (gpgcheck=0)"
fi

DNF=(dnf -y '--disablerepo=*' '--enablerepo=fawusk')

echo "== Install fawusk =="
"${DNF[@]}" install fawusk
test -x /usr/bin/fawusk || { echo "/usr/bin/fawusk is missing or not executable"; exit 1; }
test -x /usr/bin/fawusk-cli || { echo "/usr/bin/fawusk-cli is missing or not executable"; exit 1; }
FAW_MODE="$(stat -c '%a' /usr/bin/fawusk)"
CLI_MODE="$(stat -c '%a' /usr/bin/fawusk-cli)"
echo "fawusk mode=$FAW_MODE fawusk-cli mode=$CLI_MODE"
[ "$FAW_MODE" = "755" ] || { echo "unexpected /usr/bin/fawusk mode: $FAW_MODE"; exit 1; }
[ "$CLI_MODE" = "755" ] || { echo "unexpected /usr/bin/fawusk-cli mode: $CLI_MODE"; exit 1; }
test -f /usr/share/applications/fawusk.desktop || { echo "desktop entry missing"; exit 1; }
test -f /usr/share/icons/hicolor/256x256/apps/fawusk.png || { echo "icon missing"; exit 1; }

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

echo "== Versions =="
/usr/bin/fawusk --version | tee "$WORK/fawusk-version.txt"
/usr/bin/fawusk-cli --version | tee "$WORK/fawusk-cli-version.txt"
grep -q 'Fawusk beta 10' "$WORK/fawusk-version.txt"
grep -q 'Fawusk CLI beta 10' "$WORK/fawusk-cli-version.txt"
rpm -q fawusk

mkdir -p "$WORK/src/sub"
printf 'fawusk rpm docker test\n' > "$WORK/src/a.txt"
head -c 262144 /dev/urandom > "$WORK/src/b.bin"
printf 'nested\n' > "$WORK/src/sub/c.txt"

echo "== FAW 5 CLI smoke =="
/usr/bin/fawusk-cli pack -o "$WORK/sample.faw" "$WORK/src"
/usr/bin/fawusk-cli list "$WORK/sample.faw" > "$WORK/list.txt"
grep -q 'a.txt' "$WORK/list.txt"
grep -q 'b.bin' "$WORK/list.txt"
grep -q 'c.txt' "$WORK/list.txt"
/usr/bin/fawusk-cli verify "$WORK/sample.faw"
/usr/bin/fawusk verify "$WORK/sample.faw"
/usr/bin/fawusk list "$WORK/sample.faw" > "$WORK/full-list.txt"
grep -q 'a.txt' "$WORK/full-list.txt"
/usr/bin/fawusk-cli unpack "$WORK/sample.faw" -d "$WORK/out"
cmp "$WORK/src/a.txt" "$WORK/out/src/a.txt"
cmp "$WORK/src/b.bin" "$WORK/out/src/b.bin"
cmp "$WORK/src/sub/c.txt" "$WORK/out/src/sub/c.txt"

echo "== ZIP CLI smoke =="
/usr/bin/fawusk-cli pack -o "$WORK/sample.zip" "$WORK/src"
/usr/bin/fawusk-cli list "$WORK/sample.zip" > "$WORK/zip-list.txt"
grep -q 'a.txt' "$WORK/zip-list.txt"
/usr/bin/fawusk-cli verify "$WORK/sample.zip"

echo "== CustomAV scan mode =="
/usr/bin/fawusk --scan-customav "$WORK/sample.faw" --report "$WORK/av-report.json"
test -s "$WORK/av-report.json"

echo "== Reinstall/update =="
"${DNF[@]}" reinstall fawusk
test -x /usr/bin/fawusk
test -x /usr/bin/fawusk-cli
/usr/bin/fawusk-cli --version > "$WORK/fawusk-cli-version-2.txt"
grep -q 'Fawusk CLI beta 10' "$WORK/fawusk-cli-version-2.txt"

echo "== Remove =="
"${DNF[@]}" remove fawusk
if [ -e /usr/bin/fawusk ] || [ -e /usr/bin/fawusk-cli ]; then
  echo "binaries still exist after dnf remove"
  exit 1
fi
if [ -e /usr/share/applications/fawusk.desktop ] || [ -e /usr/share/icons/hicolor/256x256/apps/fawusk.png ]; then
  echo "desktop/icon files still exist after dnf remove"
  exit 1
fi
if rpm -q fawusk >/dev/null 2>&1; then
  echo "rpm still reports fawusk installed after remove"
  exit 1
fi

echo "PASS linux RPM docker integration: install, CLI smoke, reinstall, remove"
EOS
chmod +x "$WORK/in-container.sh"

echo "ci_linux_docker_rpm_test: image=$IMAGE (Red OS is not on Docker Hub; documented RPM-based stand-in)"
docker pull "$IMAGE"
docker run --rm --name "$CONTAINER_NAME" \
  -v "$REPO_ABS:/opt/fawusk-repo:ro" \
  -v "$WORK:/ci:ro" \
  "$IMAGE" bash /ci/in-container.sh
