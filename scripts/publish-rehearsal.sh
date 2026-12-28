#!/usr/bin/env bash
set -euo pipefail
# shellcheck source=scripts/publish-image.sh
source "$(dirname "$0")/publish-image.sh"

validate_publish_version
verify_loaded_images

state=$(mktemp -d)
IMAGE=
cleanup_rehearsal() {
	if [[ -n $IMAGE ]]; then
		docker image rm "$IMAGE:$VERSION-amd64" "$IMAGE:$VERSION-arm64" > /dev/null 2>&1 || :
	fi
	if [[ -s $state/registry.cid ]]; then
		docker rm --force --volumes "$(<"$state/registry.cid")" > /dev/null 2>&1 || :
	fi
	rm -rf -- "$state"
}
trap cleanup_rehearsal EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# Docker Official Image library/registry:3.0.0 的多架构索引；端口只向本机开放。
registry_image=docker.io/library/registry@sha256:6c5666b861f3505b116bb9aa9b25175e71210414bd010d92035ff64018f9457e
docker run --detach --rm --cidfile "$state/registry.cid" --publish 127.0.0.1::5000 "$registry_image" > /dev/null
registry_id=$(<"$state/registry.cid")
registry_host=$(docker port "$registry_id" 5000/tcp)
[[ $registry_host =~ ^127\.0\.0\.1:[0-9]+$ ]] || publish_error "本地镜像仓库没有绑定到回环地址：$registry_host"
IMAGE=$registry_host/mofubot
registry_token=
registry_url=http://$registry_host/v2/mofubot

for ((attempt=0; attempt < 30; attempt++)); do
	if registry_curl --connect-timeout 1 --max-time 1 --fail --output /dev/null "http://$registry_host/v2/" 2>/dev/null; then
		break
	fi
	sleep 1
done
if ((attempt == 30)); then
	docker logs "$registry_id" >&2 || :
	publish_error '本地镜像仓库未就绪'
fi

publish_version_image ''
first_digest=$version_digest
publish_version_image "$first_digest"
printf '本地镜像仓库演练通过：%s（linux/amd64、linux/arm64），重跑摘要一致：%s\n' "$VERSION" "$version_digest"
