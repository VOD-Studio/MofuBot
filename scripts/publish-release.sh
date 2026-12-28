#!/usr/bin/env bash
set -euo pipefail
# shellcheck source=scripts/publish-image.sh
source "$(dirname "$0")/publish-image.sh"

validate_publish_version
input_path=${1:-}
[[ -d $input_path && -s $input_path/image-amd64.tar && -s $input_path/image-arm64.tar ]] ||
	publish_error "缺少 linux/amd64 或 linux/arm64 镜像归档：$input_path"

tag=v$VERSION
ref=refs/tags/$tag
repo_api=repos/$GITHUB_REPOSITORY
notes_prefix="\`$IMAGE:$VERSION\`，摘要 \`"

read_git_tag() {
	local tag_sha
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
}

read_release_digest() {
	jq -er --arg tag "$tag" --arg prefix "$notes_prefix" '
		select(.tag_name == $tag and .prerelease == false and (.draft | type == "boolean"))
		| .body | gsub("\r\n"; "\n") | split("\n") | map(select(startswith($prefix)))
		| select(length == 1) | .[0] | ltrimstr($prefix)
		| select(test("^sha256:[0-9a-f]{64}`$")) | rtrimstr("`")
	' <<< "$1" || publish_error "$tag 的 GitHub Release 类型不符或缺少唯一、有效的镜像摘要"
}

read_git_tag

releases=$(gh api --paginate --slurp "$repo_api/releases?per_page=100")
release=$(jq -ce --arg tag "$tag" '
	[.[][] | select(.tag_name == $tag)] | if length <= 1 then .[0] // {} else error("重复的 GitHub Release") end
' <<< "$releases")
expected_digest=
if [[ $release != '{}' ]]; then
	expected_digest=$(read_release_digest "$release")
	if [[ $tag_object == '{}' ]]; then
		jq -e --arg sha "$GITHUB_SHA" '.draft == true and .target_commitish == $sha' <<< "$release" > /dev/null ||
			publish_error "$tag 的 GitHub Release 已存在，但没有可核验的标签或草稿目标"
	fi
fi

docker image load --input "$input_path/image-amd64.tar"
docker image load --input "$input_path/image-arm64.tar"
verify_loaded_images

publish_init

read_floating_tag() {
	local name=$1 out_digest_var=$2 out_version_var=$3
	local file=$state/float-${name}.json cfg_file=$state/float-${name}-config.json
	local d='' v='' cfg=''
	if registry_manifest "$name" "$file"; then
		d=$manifest_digest
		cfg=$(registry_config_digest "$file" amd64)
		registry_config "$cfg" "$cfg_file"
		v=$(jq -er '.config.Labels["org.opencontainers.image.version"]' "$cfg_file") ||
			publish_error "$IMAGE:$name 没有版本标签，不能安全更新"
		[[ $v =~ $version_pattern ]] || publish_error "$IMAGE:$name 的版本无效：$v"
	fi
	printf -v "$out_digest_var" '%s' "$d"
	printf -v "$out_version_var" '%s' "$v"
}

latest_digest=
latest_version=
read_floating_tag latest latest_digest latest_version
if [[ $latest_version == "$VERSION" ]]; then
	[[ -z $expected_digest || $expected_digest == "$latest_digest" ]] ||
		publish_error "$IMAGE:latest 与同版本 GitHub Release 的摘要冲突"
	expected_digest=$latest_digest
fi

published_versions=$(jq -r --arg pattern "$version_pattern" '
	.[][] | select(.draft == false and .prerelease == false)
	| .tag_name | select(startswith("v")) | ltrimstr("v") | select(test($pattern))
' <<< "$releases")

newest_matching() {
	local prefix=$1 extra=$2
	{
		printf '%s\n' "$VERSION"
		[[ -n $extra ]] && printf '%s\n' "$extra"
		printf '%s\n' "$published_versions"
	} | grep -E "$prefix" | LC_ALL=C sort -V | tail -n 1
}

make_latest=false
if [[ $(newest_matching '.*' "$latest_version") == "$VERSION" ]]; then
	make_latest=true
fi

minor_tag=${VERSION%.*}
minor_digest=
minor_version=
read_floating_tag "$minor_tag" minor_digest minor_version
make_minor=false
if [[ $(newest_matching "^${minor_tag//./\\.}\\." "$minor_version") == "$VERSION" ]]; then
	make_minor=true
fi

major_tag=${VERSION%%.*}
major_digest=
major_version=
make_major=false
if [[ $major_tag != 0 ]]; then
	read_floating_tag "$major_tag" major_digest major_version
	if [[ $(newest_matching "^${major_tag}\\." "$major_version") == "$VERSION" ]]; then
		make_major=true
	fi
fi

publish_version_image "$expected_digest"
notes_line="$notes_prefix$version_digest\`"
if [[ $release == '{}' || $(jq -r '.draft' <<< "$release") == true ]]; then
	# 不依赖创建草稿时自动打标签；Git 标签只能指向本次验证过的提交。
	if [[ $tag_object == '{}' ]]; then
		gh api --method POST "$repo_api/git/refs" -f "ref=$ref" -f "sha=$GITHUB_SHA" > /dev/null
	fi
	if [[ $release == '{}' ]]; then
		{
			./scripts/release-notes.sh
			printf '\n### 镜像\n\n%s\n' "$notes_line"
		} > "$state/notes.md"
		release=$(gh api --method POST "$repo_api/releases" -f "tag_name=$tag" -f "target_commitish=$GITHUB_SHA" \
			-f "name=$tag" -F "body=@$state/notes.md" -F draft=true)
	fi

	release_id=$(jq -er '.id | select(type == "number")' <<< "$release")
	# 按 ID 读回草稿；按 Git 标签查询不保证能取到未公开的 Release。
	release=$(gh api "$repo_api/releases/$release_id")
	release_digest=$(read_release_digest "$release")
	[[ $release_digest == "$version_digest" ]] || publish_error "$tag 的 GitHub Release 与版本镜像摘要不符"
	read_git_tag
	[[ $tag_object != '{}' ]] || publish_error "$tag 的 GitHub Release 缺少可核验的 Git 标签"
	verify_version_tag "$release_digest"
	if [[ $(jq -r '.draft' <<< "$release") == true ]]; then
		# PATCH 的 draft 是布尔值，make_latest 是字符串；不重写标签或说明。
		release=$(gh api --method PATCH "$repo_api/releases/$release_id" -F draft=false -f "make_latest=$make_latest")
		release_digest=$(read_release_digest "$release")
		[[ $release_digest == "$version_digest" && $(jq -r '.draft' <<< "$release") == false ]] ||
			publish_error "$tag 的 GitHub Release 未按预期发布"
	fi
fi

# 只有版本镜像、标签、Release 都一致，才贴浮动标签；旧版本补发不回退同系列更新的版本。
if [[ $make_minor == true && $version_digest != "$minor_digest" ]]; then
	registry_set_tag "$minor_tag" "$version_manifest" "$version_type" "$version_digest"
fi
if [[ $make_major == true && $version_digest != "$major_digest" ]]; then
	registry_set_tag "$major_tag" "$version_manifest" "$version_type" "$version_digest"
fi
if [[ $make_latest == true && $version_digest != "$latest_digest" ]]; then
	registry_set_tag latest "$version_manifest" "$version_type" "$version_digest"
fi
if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
	printf '### %s\n\n%s\n' "$tag" "$notes_line" >> "$GITHUB_STEP_SUMMARY"
fi
