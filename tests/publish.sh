#!/bin/bash
# Exercise the publishing state machine without a network or token.
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export TEST_ROOT="$work" GITHUB_REPOSITORY=MoeTwT/NekoPod GITHUB_REF=refs/heads/main
GITHUB_SHA=$(git rev-parse HEAD)
TAG="v$(cat VERSION)"
spks=(dist/release/*.spk)
[[ ${#spks[@]} == 1 && "${spks[0]}" == "dist/release/NekoPod-${TAG#v}-x86_64.spk" ]]
export GITHUB_SHA TAG
unset GH_TOKEN GITHUB_TOKEN
cat >"$work/gh" <<'MOCK'
#!/bin/bash
set -eu
case "$1 $2" in
 "api repos/"*) echo "${TAG_SHA:-$GITHUB_SHA}" ;;
 "api --paginate") echo "${EXISTING:-}" ;;
 "release create")
    [[ " $* " == *" --draft --prerelease --latest=false "* ]]
    touch "$TEST_ROOT/draft" ;;
 "release upload") touch "$TEST_ROOT/resume" ;;
 "release download")
    cp -a dist/release "$5"
    if [[ -n ${CORRUPT:-} ]]; then rm "$5/NekoPod.cdx.json"; fi ;;
 "release edit")
    if [[ " $* " == *" --draft=false "* ]]; then touch "$TEST_ROOT/published"; fi ;;
 "release view") printf '{"tagName":"%s","isDraft":false,"isPrerelease":true,"assets":[1,2,3,4,5,6,7,8,9,10,11,12]}' "$TAG" ;;
 *) exit 1 ;;
esac
MOCK
chmod +x "$work/gh"
export PATH="$work:$PATH"
if TAG_SHA=wrong build/publish.sh >/dev/null; then exit 1; fi
test ! -e "$work/draft"
if CORRUPT=1 build/publish.sh >/dev/null; then exit 1; fi
test -f "$work/draft"
test ! -e "$work/published"
EXISTING='1 true true github-actions[bot]' build/publish.sh >/dev/null
test -f "$work/resume"
test -f "$work/published"
rm "$work/draft" "$work/published" "$work/resume"
EXISTING='1 false true github-actions[bot]' build/publish.sh >/dev/null
test ! -e "$work/draft"
test ! -e "$work/published"
test ! -e "$work/resume"
build/publish.sh >/dev/null
test -f "$work/published"
echo "publish tests passed"
