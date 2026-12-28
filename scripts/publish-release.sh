#!/usr/bin/env bash
set -euo pipefail
# shellcheck source=scripts/publish-registry.sh
source "$(dirname "$0")/publish-registry.sh"

version_pattern='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
[[ $VERSION =~ $version_pattern && ${#VERSION} -le 128 ]] || publish_error "无效的发布版本：$VERSION"

input_path=${1:-}
amd64_tar=
arm64_tar=
amd64_tag=mofubot:ci-amd64
arm64_tag=mofubot:ci-arm64
if [[ -d $input_path && -s $input_path/image-amd64.tar && -s $input_path/image-arm64.tar ]]; then
	amd64_tar=$input_path/image-amd64.tar
	arm64_tar=$input_path/image-arm64.tar
elif [[ -d $input_path && -s $input_path/image.tar ]]; then
	amd64_tar=$input_path/image.tar
	amd64_tag=mofubot:ci
elif [[ -s $input_path ]]; then
	amd64_tar=$input_path
	amd64_tag=mofubot:ci
else
	publish_error "没有下载到镜像归档：$input_path"
fi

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

inspect_loaded() {
	local ref_tag=$1 arch=$2
	docker image inspect "$ref_tag" --format '{{json .}}' | jq -er --arg sha "$GITHUB_SHA" --arg version "$VERSION" --arg arch "$arch" '
		select(.Os == "linux" and .Architecture == $arch
			and .Config.Labels["org.opencontainers.image.revision"] == $sha
			and .Config.Labels["org.opencontainers.image.version"] == $version)
		| .Id | select(test("^sha256:[0-9a-f]{64}$"))
	' || publish_error "归档里的 $ref_tag 与本次提交、版本或平台（linux/$arch）不符"
}

# 让 Docker 直接读取归档。镜像 ID 随存储方式不同：containerd 是清单摘要，旧的 overlay2 是配置摘要，两种都由内容算出。
docker image load --input "$amd64_tar"
amd64_id=$(inspect_loaded "$amd64_tag" amd64)
build_info=$(docker run --rm --network none --read-only "$amd64_id" version)
[[ $build_info == "$VERSION $GITHUB_SHA" ]] || publish_error "归档里的 mofubot 程序版本或 BUILD 不符：$build_info"

arm64_id=
if [[ -n $arm64_tar ]]; then
	docker image load --input "$arm64_tar"
	arm64_id=$(inspect_loaded "$arm64_tag" arm64)
fi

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

# 推送单平台镜像并把 OCI 描述符写入指定文件，不走 stdout，避免 docker push 输出混进 JSON。
push_platform_manifest() {
	local arch=$1 local_id=$2 out_file=$3 platform_tag="$VERSION-$1"
	local raw_file=$state/raw-${arch}.json leaf_file=$state/leaf-${arch}.json
	if ! registry_manifest "$platform_tag" "$raw_file"; then
		docker image tag "$local_id" "$IMAGE:$platform_tag"
		docker image push "$IMAGE:$platform_tag"
		registry_manifest "$platform_tag" "$raw_file" || publish_error "$IMAGE:$platform_tag 推送后仍不存在"
	fi
	registry_verify_platform "$raw_file" "$arch" "$local_id"
	registry_platform_manifest "$raw_file" "$arch" "$leaf_file"
	local leaf_digest leaf_type leaf_size
	leaf_digest=$(file_digest "$leaf_file") || publish_error "无法计算 linux/$arch 清单摘要"
	leaf_type=$(jq -er '.mediaType // empty' "$leaf_file" 2> /dev/null || printf '%s' "$manifest_type")
	leaf_size=$(wc -c < "$leaf_file" | tr -d '[:space:]')
	jq -n --arg mediaType "$leaf_type" --arg digest "$leaf_digest" --argjson size "$leaf_size" --arg arch "$arch" \
		'{mediaType: $mediaType, digest: $digest, size: $size, platform: {architecture: $arch, os: "linux"}}' > "$out_file"
}

version_manifest=$state/version.json
restore_version=false
if ! registry_manifest "$VERSION" "$version_manifest"; then
	if [[ -n $expected_digest ]]; then
		registry_manifest "$expected_digest" "$version_manifest" || publish_error "已记录的镜像摘要 $expected_digest 在 GHCR 中不存在"
		restore_version=true
	elif [[ -n $arm64_id ]]; then
		amd64_desc=$state/desc-amd64.json
		arm64_desc=$state/desc-arm64.json
		push_platform_manifest amd64 "$amd64_id" "$amd64_desc"
		push_platform_manifest arm64 "$arm64_id" "$arm64_desc"
		index_file=$state/index.json
		index_type='application/vnd.oci.image.index.v1+json'
		jq -n --arg mediaType "$index_type" --slurpfile amd64 "$amd64_desc" --slurpfile arm64 "$arm64_desc" \
			'{schemaVersion: 2, mediaType: $mediaType, manifests: [$amd64[0], $arm64[0]]}' > "$index_file"
		index_digest=$(file_digest "$index_file") || publish_error "无法计算多架构索引摘要"
		registry_set_tag "$VERSION" "$index_file" "$index_type" "$index_digest"
		registry_manifest "$VERSION" "$version_manifest" || publish_error "$IMAGE:$VERSION 推送后仍不存在"
	else
		docker image tag "$amd64_id" "$IMAGE:$VERSION"
		docker image push "$IMAGE:$VERSION"
		registry_manifest "$VERSION" "$version_manifest" || publish_error "$IMAGE:$VERSION 推送后仍不存在"
	fi
fi
digest=$manifest_digest
type=$manifest_type
[[ -z $expected_digest || $digest == "$expected_digest" ]] || publish_error "$IMAGE:$VERSION 与已记录的摘要冲突，不得覆盖"
registry_verify_platform "$version_manifest" amd64 "$amd64_id"
if [[ -n $arm64_id ]] && jq -e '.manifests != null' "$version_manifest" > /dev/null; then
	registry_verify_platform "$version_manifest" arm64 "$arm64_id"
fi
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

# 只有版本镜像、标签、Release 都一致，才贴浮动标签；旧版本补发不回退同系列更新的版本。
if [[ $make_minor == true && $digest != "$minor_digest" ]]; then
	registry_set_tag "$minor_tag" "$version_manifest" "$type" "$digest"
fi
if [[ $make_major == true && $digest != "$major_digest" ]]; then
	registry_set_tag "$major_tag" "$version_manifest" "$type" "$digest"
fi
if [[ $make_latest == true && $digest != "$latest_digest" ]]; then
	registry_set_tag latest "$version_manifest" "$type" "$digest"
fi
if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
	printf '### %s\n\n%s\n' "$tag" "$notes_line" >> "$GITHUB_STEP_SUMMARY"
fi
