#!/usr/bin/env bash
# 由发布脚本加载。调用方串行发布，GHCR 的标签接口不提供比较后写入。

publish_error() {
	printf '%s\n' "$*" >&2
	exit 1
}

publish_init() {
	state=$(mktemp -d) || exit 1
	trap 'rm -rf -- "$state"' EXIT
	local name=${IMAGE#ghcr.io/}
	registry_url="https://ghcr.io/v2/$name"
	registry_token=$(curl --disable --silent --show-error --fail-with-body --max-time 30 \
		--user "$GITHUB_ACTOR:$GH_TOKEN" --get --data-urlencode 'service=ghcr.io' \
		--data-urlencode "scope=repository:$name:pull,push" https://ghcr.io/token |
		jq -er '.token | select(type == "string" and length > 0)') || publish_error "无法取得 $IMAGE 的 GHCR 令牌"
	if [[ ${GITHUB_ACTIONS:-} == true ]]; then
		printf '::add-mask::%s\n' "$registry_token"
	fi
}

registry_curl() {
	local -a options
	if [[ -n $registry_token ]]; then
		options=(--header "Authorization: Bearer $registry_token")
	else
		options=(--noproxy 127.0.0.1)
	fi
	curl --disable --silent --show-error --max-time 30 "${options[@]}" "$@"
}

file_digest() {
	local checksum
	checksum=$(sha256sum < "$1") || return
	printf 'sha256:%s\n' "${checksum%% *}"
}

# 只有 GHCR 明确报告清单或镜像仓库不存在才返回 1，其他查询错误都终止发布。
registry_manifest() {
	local ref=$1 file=$2 response status actual
	local accept='application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json'
	response=$(registry_curl --header "Accept: $accept" --output "$file" \
		--write-out '%{http_code}|%header{docker-content-digest}|%{content_type}' \
		"$registry_url/manifests/$ref") || publish_error "查询 $IMAGE 的清单 $ref 失败"
	IFS='|' read -r status manifest_digest manifest_type <<< "$response"
	if [[ $status == 404 ]] && jq -e '
		(.errors | length) > 0 and all(.errors[]; .code == "MANIFEST_UNKNOWN" or .code == "NAME_UNKNOWN")
	' "$file" > /dev/null; then
		return 1
	fi
	if [[ $status != 200 ]]; then
		cat "$file" >&2
		publish_error "查询 $IMAGE 的清单 $ref 失败（HTTP ${status}）"
	fi
	manifest_type=${manifest_type%%;*}
	case $manifest_type in
		application/vnd.oci.image.index.v1+json | application/vnd.oci.image.manifest.v1+json | \
		application/vnd.docker.distribution.manifest.list.v2+json | application/vnd.docker.distribution.manifest.v2+json) ;;
		*) publish_error "$IMAGE 的清单 $ref 类型不受支持：$manifest_type" ;;
	esac
	actual=$(file_digest "$file") || publish_error "无法计算 $IMAGE 的清单 $ref 的摘要"
	[[ $manifest_digest == "$actual" && ( $ref != sha256:* || $ref == "$actual" ) ]] ||
		publish_error "$IMAGE 的清单 $ref 摘要不匹配"
	jq -e --arg type "$manifest_type" '.schemaVersion == 2 and (.mediaType // $type) == $type' "$file" > /dev/null ||
		publish_error "$IMAGE 的清单 $ref 内容与类型不符"
}

# 原样复用清单字节，不下载层，也不让工具重写清单或为它套一层索引。
registry_set_tag() {
	local tag=$1 file=$2 type=$3 digest=$4 response
	response=$(registry_curl --request PUT --header "Content-Type: $type" --data-binary "@$file" \
		--output "$state/tag-response" --write-out '%{http_code}|%header{docker-content-digest}' \
		"$registry_url/manifests/$tag") || publish_error "设置 $IMAGE:$tag 失败"
	if [[ $response != "201|$digest" ]]; then
		cat "$state/tag-response" >&2
		publish_error "设置 $IMAGE:$tag 未得到预期摘要 ${digest}（${response}）"
	fi
}

# 索引里按 os/arch 找到唯一平台清单，并校验内容；单平台清单原样复制。
registry_platform_manifest() {
	local file=$1 arch=$2 out=$3 platform
	if jq -e '.manifests != null' "$file" > /dev/null; then
		platform=$(jq -er --arg arch "$arch" '
			[.manifests[] | select(.platform.os == "linux" and .platform.architecture == $arch) | .digest]
			| select(length == 1) | .[0] | select(test("^sha256:[0-9a-f]{64}$"))
		' "$file") || publish_error "$IMAGE 的索引没有唯一的 linux/${arch} 镜像"
		registry_manifest "$platform" "$out" || publish_error "$IMAGE 的平台清单 $platform 不存在"
	else
		cp "$file" "$out"
	fi
}

# 校验清单或索引中指定架构的镜像是否与本地验证过的镜像 ID 一致（兼容 containerd 与 overlay2）。
registry_verify_platform() {
	local file=$1 arch=$2 expected_id=$3
	local resolved=${4:-$state/verify-${arch}.json} plat_digest cfg_digest
	registry_platform_manifest "$file" "$arch" "$resolved"
	plat_digest=$(file_digest "$resolved") || publish_error "无法计算 linux/${arch} 清单摘要"
	cfg_digest=$(jq -er '.config.digest | select(test("^sha256:[0-9a-f]{64}$"))' "$resolved") ||
		publish_error "$IMAGE 的 linux/${arch} 清单缺少镜像配置摘要"
	[[ $plat_digest == "$expected_id" || $cfg_digest == "$expected_id" ]] ||
		publish_error "$IMAGE 不是本次验证过的 linux/${arch} 镜像，不得覆盖"
}

# 旧版的 latest 可能是带证明文件的索引，默认校验 linux/amd64，也可指定其他架构。
registry_config_digest() {
	local file=$1 arch=${2:-amd64} config
	if jq -e '.manifests != null' "$file" > /dev/null; then
		local resolved=$state/platform-${arch}.json
		registry_platform_manifest "$file" "$arch" "$resolved"
		file=$resolved
	fi
	config=$(jq -er '.config.digest | select(test("^sha256:[0-9a-f]{64}$"))' "$file") ||
		publish_error "$IMAGE 的清单缺少镜像配置摘要"
	printf '%s\n' "$config"
}

registry_config() {
	local digest=$1 file=$2 actual
	registry_curl --fail-with-body --location --output "$file" "$registry_url/blobs/$digest" ||
		publish_error "读取 $IMAGE 的镜像配置 $digest 失败"
	actual=$(file_digest "$file") || publish_error "无法计算 $IMAGE 的镜像配置摘要"
	[[ $actual == "$digest" ]] || publish_error "$IMAGE 的镜像配置摘要不匹配"
}
