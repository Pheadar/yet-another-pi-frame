#!/bin/bash
# Build and sign a release of the frame (Git Bash or Linux).
#   deploy/release.sh v1.2.0            → dist/: Pi package + binaries for Linux, Windows, macOS
#   deploy/release.sh v1.2.0 --publish  → also creates the GitHub release (needs gh); its notes are
#                                         the "## v1.2.0" section of CHANGELOG.md, which must exist
# Every file gets two signatures: Ed25519 (.sig, ssh-keygen) and ML-DSA-65 (.mldsa, post-quantum).
# Keys stay on the maintainer's PC: ~/.ssh/yet-another-pi-frame-release and ~/.ssh/yet-another-pi-frame-release.mldsa.
set -euo pipefail
cd "$(dirname "$0")/.."
V=${1:?version, e.g. v1.2.0}
[[ $V =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "version must look like v1.2.0"; exit 1; }
KEY=${FRAME_RELEASE_KEY:-$HOME/.ssh/yet-another-pi-frame-release}
export FRAME_MLDSA_KEY=${FRAME_MLDSA_KEY:-$HOME/.ssh/yet-another-pi-frame-release.mldsa}
LD="-s -w -X main.version=$V"
# only a commit that is on main and passed CI (every platform) is built
[ -z "$(git status --porcelain)" ] || { echo "refusing: uncommitted changes; a release is built from a commit"; exit 1; }
SHA=$(git rev-parse HEAD)
git fetch -q origin main
git merge-base --is-ancestor "$SHA" origin/main || { echo "refusing: $SHA is not on origin/main; merge it first"; exit 1; }
CI=$(gh run list --commit "$SHA" --workflow ci --json status,conclusion -q '.[] | .status + "/" + .conclusion')
grep -qx 'completed/success' <<<"$CI" || { echo "refusing: CI for $SHA has not passed (runs: ${CI:-none}); see https://github.com/Pheadar/yet-another-pi-frame/actions"; exit 1; }

rm -rf dist && mkdir -p dist/pkg/build

# the release notes: this version's section of CHANGELOG.md (required)
awk -v v="## $V" '$0 == v { on = 1; next } on && /^## / { exit } on' CHANGELOG.md | sed '/./,$!d' > dist/NOTES.md
[ -s dist/NOTES.md ] || { echo "CHANGELOG.md has no section for $V"; exit 1; }

# the Raspberry Pi package: binary + installer + system files
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "$LD" -o dist/pkg/build/frame .
cp -r deploy dist/pkg/deploy
rm -rf dist/pkg/deploy/keys dist/pkg/deploy/release.sh
echo "$V" > dist/pkg/VERSION
tar --owner=0 --group=0 --numeric-owner -czf dist/yet-another-pi-frame-arm64.tar.gz -C dist/pkg build deploy VERSION
rm -rf dist/pkg

# plain binaries for other devices
for t in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64; do
  o=${t%/*} a=${t#*/} x=; [ "$o" = windows ] && x=.exe
  GOOS=$o GOARCH=$a CGO_ENABLED=0 go build -trimpath -ldflags "$LD" -o "dist/yet-another-pi-frame-$o-$a$x" .
done

go build -o dist/.signer . # this machine's build, only to sign
for f in dist/yet-another-pi-frame-*; do
  case $f in *.sig|*.mldsa) continue;; esac
  ssh-keygen -Y sign -q -f "$KEY" -n yet-another-pi-frame "$f"
  ssh-keygen -Y verify -f deploy/release-signers -I release@yet-another-pi-frame -n yet-another-pi-frame -s "$f.sig" < "$f" >/dev/null
  dist/.signer -release-sign "$f"
  dist/.signer -verify-release "$f" >/dev/null
done
rm -f dist/.signer*
(cd dist && sha256sum yet-another-pi-frame-* > SHA256SUMS)
ls -l dist
if [ "${2:-}" = --publish ]; then
  gh release create "$V" dist/* --target "$SHA" --title "$V" --notes-file dist/NOTES.md
fi
