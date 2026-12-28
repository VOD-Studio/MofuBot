#!/usr/bin/env bash
set -euo pipefail

case ${1:-} in
  check-release)
    # 官网与主程序共用更新日志解析器；重查时使用产物实际验证过的版本。
    version=${2-$(./scripts/release-notes.sh --version)}
    if [[ ! $version =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
      echo '::error::缺少有效的官网版本号' >&2
      exit 1
    fi
    # 只认正式 GitHub Release，不能把已有标签、草稿或预发布当作正式版。
    published=$(gh api --paginate --slurp "repos/$GITHUB_REPOSITORY/releases?per_page=100" |
      jq -r --arg tag "v$version" 'any(.[][]; .tag_name == $tag and .draft == false and .prerelease == false)')
    if [[ $published == true ]]; then
      printf 'version=%s\n' "$version" >> "$GITHUB_OUTPUT"
    else
      printf '::notice::v%s 尚未在 GitHub Releases 正式发布，保留当前官网\n' "$version"
    fi
    exit 0
    ;;
  check-current)
    # Actions 表达式比较不区分大小写；发布前再核对完整的 ref。
    if [[ $GITHUB_REF != refs/heads/main ]]; then
      echo '::error::官网只能从 main 发布' >&2
      exit 1
    fi
    # 发布串行执行。用当前 main 的站点改动拒绝旧运行，非站点改动不影响待发布的构建。
    git merge-base --is-ancestor "$GITHUB_SHA" refs/remotes/origin/main
    # 跟踪 site.yml 的 push 路径，并额外跟踪只在主程序发布后派发的 changelog。
    # first-parent 只看进入 main 的改动。
    newer=$(git log --first-parent -1 --format=%h "$GITHUB_SHA..refs/remotes/origin/main" -- \
      site docs changelog protocol/README.md sdk/plugin/README.md internal/persona \
      ':(glob)plugins/*/plugin.json' ':(glob)examples/*/plugin.json' \
      internal/changelog scripts/changelog scripts/release-notes.sh go.mod go.sum \
      web logo Makefile package.json pnpm-lock.yaml pnpm-workspace.yaml sdk/typescript/package.json \
      scripts/deploy-site.sh .github/actions .github/workflows/site.yml)
    if [[ -n $newer ]]; then
      printf '::notice::main 上已有较新的官网改动 %s，跳过本次发布\n' "$newer"
      printf 'current=false\n' >> "$GITHUB_OUTPUT"
    else
      printf 'current=true\n' >> "$GITHUB_OUTPUT"
    fi
    exit 0
    ;;
  deploy) ;;
  *)
    echo '用法：bash scripts/deploy-site.sh check-release [VERSION] | check-current | deploy' >&2
    exit 1
    ;;
esac

if [[ ! ${SITE_DIGEST:-} =~ ^sha256:[0-9a-f]{64}$ ]]; then
  echo '::error::缺少已验证的官网镜像摘要' >&2
  exit 1
fi
export SITE_IMAGE="${SITE_IMAGE_REPO:?请设置镜像仓库}@$SITE_DIGEST"
: "${SITE_DOMAIN:?请设置官网域名}"
compose=(docker compose -f site/compose.yml)
rollback_image=mofubot-site:rollback

site_responds() {
  # shellcheck disable=SC2016 # $1 由容器内的 shell 展开。
  timeout --kill-after=1s 4s docker exec "$1" sh -ec '
    wget -q -O /dev/null --header="Host: $1" http://127.0.0.1/
    wget -q -O /dev/null --header="Host: $1" http://127.0.0.1/docs/
  ' sh "$SITE_DOMAIN"
}

serves_image() {
  local container image_id
  container=$("${compose[@]}" ps --quiet site) || return
  [[ -n $container ]] || return 1
  image_id=$(docker container inspect --format '{{.Image}}' "$container") || return
  [[ $image_id == "$1" ]] && site_responds "$container"
}

wait_for_image() {
  local attempt
  for ((attempt = 1; attempt <= 20; attempt++)); do
    if serves_image "$1"; then return 0; fi
    sleep 1
  done
  echo '::error::未能确认容器使用指定镜像且首页与文档可访问' >&2
  return 1
}

if ! timeout --kill-after=5s 90s docker pull "$SITE_IMAGE"; then
  sleep 10
  if ! timeout --kill-after=5s 90s docker pull "$SITE_IMAGE"; then
    echo '::error::拉取官网镜像失败，当前容器未改动' >&2
    exit 1
  fi
fi
candidate=$(docker image inspect --format '{{.Id}}' "$SITE_IMAGE")
metadata=$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}} {{index .Config.Labels "org.opencontainers.image.version"}}' "$SITE_IMAGE")
if [[ $metadata != "${GITHUB_SHA:?缺少部署提交} ${SITE_VERSION:?缺少已验证的官网版本}" ]]; then
  echo '::error::拉取到的镜像与本次验证的提交或正式版不符，当前容器未改动' >&2
  exit 1
fi

# 用独立的本地标签保留健康镜像，不能在回滚时重新解析可能已改动的 latest。
previous=
container=$("${compose[@]}" ps --quiet site)
if [[ -n $container ]]; then
  # 即使中间只改了其他模块，重跑也不能替换已经部署的较新提交。
  running_revision=$(docker container inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$container")
  if [[ $running_revision =~ ^[0-9a-f]{40}$ && $running_revision != "$GITHUB_SHA" ]]; then
    if git merge-base --is-ancestor "$GITHUB_SHA" "$running_revision"; then
      printf '::notice::官网正在使用较新的提交 %s，跳过部署\n' "$running_revision"
      exit 0
    else
      status=$?
      if ((status != 1)); then exit "$status"; fi
    fi
  fi
  if site_responds "$container"; then
    previous=$(docker container inspect --format '{{.Image}}' "$container")
    docker image tag "$previous" "$rollback_image"
  fi
fi

recover() {
  local status=$? container image_id
  if ((status == 0)); then return; fi
  timeout 10s "${compose[@]}" logs --tail=50 site || :
  if [[ -n $previous ]]; then
    if serves_image "$previous"; then
      echo '::error::部署失败，继续使用原有健康版本' >&2
    elif SITE_IMAGE="$rollback_image" timeout --kill-after=5s 30s "${compose[@]}" up -d --pull never site && wait_for_image "$previous"; then
      echo '::error::部署失败，已回滚到原有健康版本' >&2
    else
      echo '::error::部署和回滚均失败，请检查官网容器' >&2
    fi
  else
    # 首次部署失败时仅移除本次候选容器，不移除已有的其他版本。
    if container=$("${compose[@]}" ps --all --quiet site) && [[ -n $container ]] &&
      image_id=$(docker container inspect --format '{{.Image}}' "$container") && [[ $image_id == "$candidate" ]]; then
      if ! timeout 15s "${compose[@]}" rm --stop --force site; then
        echo '::error::未能移除部署失败的容器' >&2
      fi
    fi
  fi
  exit "$status"
}
trap recover EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

timeout --kill-after=5s 30s "${compose[@]}" up -d --pull never site
wait_for_image "$candidate"
printf '已验证官网容器：%s\n' "$SITE_IMAGE"
