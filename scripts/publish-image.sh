#!/usr/bin/env bash
# shellcheck source=scripts/publish-registry.sh
source "$(dirname "${BASH_SOURCE[0]}")/publish-registry.sh"

version_pattern='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'

validate_publish_version() {
	[[ ${VERSION:-} =~ $version_pattern && ${#VERSION} -le 128 ]] || publish_error "无效的发布版本：${VERSION:-}"
}

inspect_loaded_image() {
	local arch=$1 ref_tag=mofubot:ci-$1
	docker image inspect "$ref_tag" --format '{{json .}}' | jq -er --arg sha "$GITHUB_SHA" --arg version "$VERSION" --arg arch "$arch" '
		select(.Os == "linux" and .Architecture == $arch
			and .Config.Labels["org.opencontainers.image.revision"] == $sha
			and .Config.Labels["org.opencontainers.image.version"] == $version)
		| .Id | select(test("^sha256:[0-9a-f]{64}$"))
	' || publish_error "镜像 $ref_tag 与本次提交、版本或平台（linux/$arch）不符"
}

verify_loaded_images() {
	local build_info
	amd64_id=$(inspect_loaded_image amd64) || exit 1
	arm64_id=$(inspect_loaded_image arm64) || exit 1
	build_info=$(docker run --rm --network none --read-only "$amd64_id" version)
	[[ $build_info == "$VERSION $GITHUB_SHA" ]] || publish_error "镜像里的 mofubot 程序版本或 BUILD 不符：$build_info"
}

# 描述符只写文件，docker push 的日志不进入 JSON。
push_platform_manifest() {
	local arch=$1 local_id=$2 out_file=$3 platform_tag="$VERSION-$1"
	local raw_file=$state/raw-${arch}.json leaf_file=$state/leaf-${arch}.json
	if ! registry_manifest "$platform_tag" "$raw_file"; then
		docker image tag "$local_id" "$IMAGE:$platform_tag"
		docker image push "$IMAGE:$platform_tag"
		registry_manifest "$platform_tag" "$raw_file" || publish_error "$IMAGE:$platform_tag 推送后仍不存在"
	fi
	registry_verify_platform "$raw_file" "$arch" "$local_id" "$leaf_file"
	local leaf_size
	leaf_size=$(wc -c < "$leaf_file" | tr -d '[:space:]')
	jq -n --arg mediaType "$manifest_type" --arg digest "$manifest_digest" --argjson size "$leaf_size" --arg arch "$arch" \
		'{mediaType: $mediaType, digest: $digest, size: $size, platform: {architecture: $arch, os: "linux"}}' > "$out_file"
}

verify_version_index() {
	jq -e '.manifests | type == "array"' "$version_manifest" > /dev/null ||
		publish_error "$IMAGE:$VERSION 不是多架构索引，不得覆盖"
	registry_verify_platform "$version_manifest" amd64 "$amd64_id"
	registry_verify_platform "$version_manifest" arm64 "$arm64_id"
}

verify_version_tag() {
	registry_manifest "$VERSION" "$version_manifest" || publish_error "$IMAGE:$VERSION 不存在"
	[[ $manifest_digest == "$1" ]] || publish_error "$IMAGE:$VERSION 与已记录的摘要冲突，不得覆盖"
}

publish_version_image() {
	local expected_digest=$1 restore_version=false
	version_manifest=$state/version.json
	if registry_manifest "$VERSION" "$version_manifest"; then
		[[ -z $expected_digest || $manifest_digest == "$expected_digest" ]] ||
			publish_error "$IMAGE:$VERSION 与已记录的摘要冲突，不得覆盖"
	elif [[ -n $expected_digest ]]; then
		registry_manifest "$expected_digest" "$version_manifest" ||
			publish_error "已记录的镜像摘要 $expected_digest 在 $IMAGE 中不存在"
		restore_version=true
	else
		local amd64_desc=$state/desc-amd64.json arm64_desc=$state/desc-arm64.json
		local index_type='application/vnd.oci.image.index.v1+json' index_digest
		push_platform_manifest amd64 "$amd64_id" "$amd64_desc"
		push_platform_manifest arm64 "$arm64_id" "$arm64_desc"
		jq -n --arg mediaType "$index_type" --slurpfile amd64 "$amd64_desc" --slurpfile arm64 "$arm64_desc" \
			'{schemaVersion: 2, mediaType: $mediaType, manifests: [$amd64[0], $arm64[0]]}' > "$version_manifest"
		index_digest=$(file_digest "$version_manifest") || publish_error '无法计算多架构索引摘要'
		registry_set_tag "$VERSION" "$version_manifest" "$index_type" "$index_digest"
		verify_version_tag "$index_digest"
	fi
	version_digest=$manifest_digest
	version_type=$manifest_type
	verify_version_index
	if [[ $restore_version == true ]]; then
		registry_set_tag "$VERSION" "$version_manifest" "$version_type" "$version_digest"
		verify_version_tag "$version_digest"
	fi
}
