#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(cat VERSION)
[[ "$version" =~ ^0\.[0-9]+\.[0-9]+-[0-9]{4}$ && "$TAG" == "v$version" ]]
[[ "$GITHUB_REPOSITORY" == MoeTwT/NekoPod && "$GITHUB_REF" == refs/heads/main ]]
[[ "$(git rev-parse HEAD)" == "$GITHUB_SHA" ]]
verify_tag() {
    local sha
    sha=$(gh api "repos/$GITHUB_REPOSITORY/git/ref/tags/$TAG" --jq .object.sha)
    [[ "$sha" == "$GITHUB_SHA" ]]
}
verify_tag
assets="$PWD/dist/release"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
(
    cd "$assets"
    sha256sum --strict -c SHA256SUMS
    sha256sum --strict -c MCP-SHA256SUMS
    packages=(*.spk)
    [[ ${#packages[@]} == 1 && "${packages[0]}" == "NekoPod-$version-x86_64.spk" ]]
    test "$(wc -l < SHA256SUMS)" = 11
    { echo SHA256SUMS; cut -c67- SHA256SUMS; } | sort > "$work/expected"
    find . -mindepth 1 -maxdepth 1 -printf '%f\n' | sort > "$work/actual"
    diff -u "$work/expected" "$work/actual"
)
prefix="https://github.com/$GITHUB_REPOSITORY/blob/$TAG"
{
    echo "适用于 DSM 7.3 x86_64 的原生 Podman 开发预览，建议仅用于隔离测试。"
    echo
    echo "下载 [NekoPod-$version-x86_64.spk](https://github.com/$GITHUB_REPOSITORY/releases/download/$TAG/NekoPod-$version-x86_64.spk)，对照 SHA256SUMS 校验。"
    echo
    echo "首次安装及升级前请阅读[安装说明]($prefix/docs/INSTALL.md)。升级 SPK 不会替换独立的本机管理服务。请先备份，缺少 seccomp 的设备仅运行可信镜像。"
    echo
    awk '/^## / {if (++n == 2) exit} n == 1' CHANGELOG.md | sed "s|(docs/|($prefix/docs/|g"
    echo "[依赖说明]($prefix/docs/THIRD_PARTY.md) · [测试范围]($prefix/docs/TESTING.md) · [只读 MCP]($prefix/docs/MCP.md)"
    echo
    echo "Commit \`$GITHUB_SHA\`"
} > "$work/notes"
# An existing published release is immutable. Retry only our own draft.
releases=$(gh api --paginate "repos/$GITHUB_REPOSITORY/releases?per_page=100" --jq ".[] | select(.tag_name == \"$TAG\") | [.id,.draft,.prerelease,.author.login] | @tsv")
if [[ -n "$releases" ]]; then
    read -r release_id draft preview author <<< "$releases"
    [[ "$preview" == true ]]
    if [[ "$draft" == false ]]; then
        echo "Already published $TAG"
        exit 0
    fi
    [[ "$author" == 'github-actions[bot]' ]]
    [[ "$release_id" =~ ^[0-9]+$ ]]
    gh release edit "$TAG" --draft --notes-file "$work/notes"
    gh release upload "$TAG" --clobber "$assets"/*
else
    gh release create "$TAG" --verify-tag --draft --prerelease --latest=false \
    --title "NekoPod $version · 开发预览" --notes-file "$work/notes" "$assets"/*
fi
gh release download "$TAG" --dir "$work/remote"
diff -qr "$assets" "$work/remote"
(cd "$work/remote" && sha256sum --strict -c SHA256SUMS)
verify_tag
gh release edit "$TAG" --draft=false --prerelease --latest=false
gh release view "$TAG" --json tagName,isDraft,isPrerelease,assets > "$work/result"
jq -e --arg tag "$TAG" '.tagName==$tag and .isPrerelease and (.isDraft|not) and (.assets|length)==12' "$work/result"
