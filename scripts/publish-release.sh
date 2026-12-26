#!/usr/bin/env bash
set -euo pipefail
# shellcheck source=scripts/publish-registry.sh
source "$(dirname "$0")/publish-registry.sh"

version_pattern='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
[[ $VERSION =~ $version_pattern && ${#VERSION} -le 128 ]] || publish_error "无效的发布版本：$VERSION"
[[ -s $1 ]] || publish_error "没有下载到镜像归档：$1"

tag=v$VERSION
ref=refs/tags/$tag
repo_api=repos/$GITHUB_REPOSITORY
notes_prefix="\`$IMAGE:$VERSION\`，摘要 \`"

# 查询集合，再按完整名称匹配。不存在是空结果，不靠 gh 的错误文案区分 404。
tag_object=$(gh api "$repo_api/git/matching-refs/tags/$tag" | jq -ce --arg ref "$ref" '
	[.[] | select(.ref == $ref)] | .[0].object // {}
')
# 历史标签也可能是附注标签，用它最终指向的提交对账。
while [[ $(jq -r '.type' <<< "$tag_object") == tag ]]; do
	tag_sha=$(jq -er '.sha | select(test("^[0-9a-f]{40}$"))' <<< "$tag_object")
	tag_object=$(gh api "$repo_api/git/tags/$tag_sha" | jq -ce '.object | objects')
done
if [[ $tag_object != '{}' ]]; then
	jq -e --arg sha "$GITHUB_SHA" '.type == "commit" and .sha == $sha' <<< "$tag_object" > /dev/null ||
		publish_error "$tag 已指向其他提交，不得移动"
fi

releases=$(gh api --paginate --slurp "$repo_api/releases?per_page=100")
release=$(jq -ce --arg tag "$tag" '
	[.[][] | select(.tag_name == $tag)] | if length <= 1 then .[0] // {} else error("重复的 GitHub Release") end
' <<< "$releases")
expected_digest=
if [[ $release != '{}' ]]; then
	[[ $tag_object != '{}' ]] || publish_error "$tag 的 GitHub Release 已存在，但没有可核验的标签"
	jq -e '.prerelease == false' <<< "$release" > /dev/null || publish_error "$tag 已被预发布占用"
	expected_digest=$(jq -er --arg prefix "$notes_prefix" '
		.body | gsub("\r\n"; "\n") | split("\n") | map(select(startswith($prefix)))
		| select(length == 1) | .[0] | ltrimstr($prefix)
		| select(test("^sha256:[0-9a-f]{64}`$")) | rtrimstr("`")
	' <<< "$release") || publish_error "$tag 的 GitHub Release 缺少唯一、有效的镜像摘要"
fi

# 让 Docker 直接读取归档。镜像 ID 随存储方式不同：containerd 是清单摘要，旧的 overlay2 是配置摘要，两种都由内容算出。
docker image load --input "$1"
image_id=$(docker image inspect mofubot:ci --format '{{json .}}' | jq -er --arg sha "$GITHUB_SHA" --arg version "$VERSION" '
	select(.Os == "linux" and .Architecture == "amd64"
		and .Config.Labels["org.opencontainers.image.revision"] == $sha
		and .Config.Labels["org.opencontainers.image.version"] == $version)
	| .Id | select(test("^sha256:[0-9a-f]{64}$"))
') || publish_error "归档里的 mofubot:ci 与本次提交、版本或平台不符"
build_info=$(docker run --rm --network none --read-only "$image_id" version)
[[ $build_info == "$VERSION $GITHUB_SHA" ]] || publish_error "归档里的 mofubot 程序版本或 BUILD 不符：$build_info"

publish_init
latest_digest=
latest_version=
if registry_manifest latest "$state/latest.json"; then
	latest_digest=$manifest_digest
	config=$(registry_config_digest "$state/latest.json")
	registry_config "$config" "$state/latest-config.json"
	latest_version=$(jq -er '.config.Labels["org.opencontainers.image.version"]' "$state/latest-config.json") ||
		publish_error "$IMAGE:latest 没有版本标签，不能安全更新"
	[[ $latest_version =~ $version_pattern ]] || publish_error "$IMAGE:latest 的版本无效：$latest_version"
	if [[ $latest_version == "$VERSION" ]]; then
		[[ -z $expected_digest || $expected_digest == "$latest_digest" ]] ||
			publish_error "$IMAGE:latest 与同版本 GitHub Release 的摘要冲突"
		expected_digest=$latest_digest
	fi
fi
newest=$({
	printf '%s\n' "$VERSION" "$latest_version"
	jq -r --arg pattern "$version_pattern" '
		.[][] | select(.draft == false and .prerelease == false)
		| .tag_name | select(startswith("v")) | ltrimstr("v") | select(test($pattern))
	' <<< "$releases"
} | LC_ALL=C sort -V | tail -n 1)
make_latest=false
if [[ $newest == "$VERSION" ]]; then
	make_latest=true
fi

version_manifest=$state/version.json
restore_version=false
if ! registry_manifest "$VERSION" "$version_manifest"; then
	if [[ -n $expected_digest ]]; then
		registry_manifest "$expected_digest" "$version_manifest" || publish_error "已记录的镜像摘要 $expected_digest 在 GHCR 中不存在"
		restore_version=true
	else
		docker image tag "$image_id" "$IMAGE:$VERSION"
		docker image push "$IMAGE:$VERSION"
		registry_manifest "$VERSION" "$version_manifest" || publish_error "$IMAGE:$VERSION 推送后仍不存在"
	fi
fi
digest=$manifest_digest
type=$manifest_type
[[ -z $expected_digest || $digest == "$expected_digest" ]] || publish_error "$IMAGE:$VERSION 与已记录的摘要冲突，不得覆盖"
remote_image_id=$(registry_config_digest "$version_manifest")
[[ $digest == "$image_id" || $remote_image_id == "$image_id" ]] || publish_error "$IMAGE:$VERSION 不是本次验证过的镜像，不得覆盖"
if [[ $restore_version == true ]]; then
	registry_set_tag "$VERSION" "$version_manifest" "$type" "$digest"
fi

if [[ $tag_object == '{}' ]]; then
	gh api --method POST "$repo_api/git/refs" -f "ref=$ref" -f "sha=$GITHUB_SHA" > /dev/null
fi
notes_line="$notes_prefix$digest\`"
if [[ $release == '{}' ]]; then
	{
		./scripts/release-notes.sh
		printf '\n### 镜像\n\n%s\n' "$notes_line"
	} > "$state/notes.md"
	gh release create "$tag" --repo "$GITHUB_REPOSITORY" --target "$GITHUB_SHA" --verify-tag \
		--title "$tag" --notes-file "$state/notes.md" --latest="$make_latest"
elif [[ $(jq -r '.draft' <<< "$release") == true ]]; then
	release_id=$(jq -er '.id' <<< "$release")
	gh api --method PATCH "$repo_api/releases/$release_id" -F draft=false -f "make_latest=$make_latest" > /dev/null
fi

# 只有版本镜像、标签、Release 都一致，才贴 latest；旧版本补发不回退它。
if [[ $make_latest == true && $digest != "$latest_digest" ]]; then
	registry_set_tag latest "$version_manifest" "$type" "$digest"
fi
if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
	printf '### %s\n\n%s\n' "$tag" "$notes_line" >> "$GITHUB_STEP_SUMMARY"
fi
