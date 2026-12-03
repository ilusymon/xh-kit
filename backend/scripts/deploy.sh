#!/usr/bin/env bash
set -euo pipefail

die() { echo "部署失败：$*" >&2; exit 1; }

if [[ ${1:-} == --help || ${1:-} == -h ]]; then
    echo "用法：bash deploy.sh [--sync-only] [develop/版本 | release/版本 | fix/版本 | master | main]"
    echo "环境目录由 XH_DEPLOY_ENV 选择，默认 production；环境文件可用 XH_ENV_FILE 指定。"
    exit 0
fi
sync_only=false
if [[ ${1:-} == --sync-only ]]; then
    sync_only=true
    shift
fi
(( $# <= 1 )) || die "只接受一个分支名，查看帮助请用 --help"
script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
deployment_name=${XH_DEPLOY_ENV:-production}
[[ $deployment_name =~ ^[a-zA-Z0-9_-]+$ ]] || die "环境目录名无效"
remote=https://gitee.com/ilusymon/xh-kit.git

if repo_root=$(git -C "$script_dir" rev-parse --show-toplevel 2>/dev/null); then
    [[ $sync_only == false ]] || die "--sync-only 用于独立部署目录"
    git_dir=$(git -C "$repo_root" rev-parse --absolute-git-dir)
    deployment_dir="$repo_root/backend/deployments/$deployment_name"
    branch=${1:-$(git -C "$repo_root" branch --show-current)}
    compose_file=""
else
    # 独立服务目录中放置 Compose、环境文件和本脚本。
    deployment_dir="$script_dir"
    git_dir="$deployment_dir/.deploy-repo.git"
    [[ -f "$git_dir/HEAD" ]] || git init --bare --quiet "$git_dir"
    branch=${1:-master}
    compose_file="$deployment_dir/docker-compose.yml"
    [[ -r $compose_file ]] || die "缺少 $compose_file"
fi
env_file=${XH_ENV_FILE:-$deployment_dir/.env}
[[ -r $env_file ]] || die "缺少可读取的环境文件"
env_file="$(cd -- "$(dirname -- "$env_file")" && pwd -P)/$(basename -- "$env_file")"
[[ -n $branch ]] || die "当前处于 detached HEAD，请指定远端分支名"
case "$branch" in
    develop/*) suffix=bata ;;
    release/*|master|main) suffix=release ;;
    fix/*) suffix=fix ;;
    *) die "不支持的分支：$branch，查看帮助请用 --help" ;;
esac
version=${branch##*/}
[[ $branch == "$version" || ${branch#*/} == "$version" ]] || die "分支格式应为 类型/版本"
[[ $version =~ ^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,110}$ ]] || die "版本号不能用于 Docker 镜像标签：$version"
git check-ref-format "refs/heads/$branch" || die "无效分支名"

# 序号按镜像版本和后缀保存，并锁住整次部署，防止并发替换服务。
state="$git_dir/kit-api-deploy"
command -v flock >/dev/null || die "服务器需要安装 flock（util-linux）"
mkdir -p -- "$state"
exec 9>"$state/deploy.lock"
flock -n 9 || die "另一个部署正在执行"

git --git-dir="$git_dir" fetch --no-tags "$remote" "+refs/heads/$branch:refs/remotes/origin/$branch"
commit=$(git --git-dir="$git_dir" rev-parse --verify "refs/remotes/origin/$branch^{commit}")
dockerfile_path="backend/deployments/$deployment_name/Dockerfile"
git --git-dir="$git_dir" cat-file -e "$commit:$dockerfile_path" || die "分支缺少 $dockerfile_path"
if [[ -n $compose_file ]]; then
    checkout="$state/source"
    source_backend="$deployment_dir/backend"
    target=".deploy-repo.git/kit-api-deploy/source/backend"
    if [[ -e $source_backend || -L $source_backend ]]; then
        [[ -L $source_backend && $(readlink "$source_backend") == "$target" ]] || die "$source_backend 已被其他文件占用"
    fi
    if [[ ! -e $checkout ]]; then
        git --git-dir="$git_dir" worktree add --detach "$checkout" "$commit"
    else
        [[ -z $(git -C "$checkout" status --porcelain) ]] || die "源码目录有本地修改，请先处理"
        git -C "$checkout" switch --detach "$commit"
    fi
    [[ -L $source_backend ]] || ln -s "$target" "$source_backend"
    if [[ $sync_only == true ]]; then
        echo "源码已同步：$source_backend（$branch @ ${commit:0:12}）"
        exit 0
    fi
else
    source_dir=$(mktemp -d)
    trap 'rm -rf -- "$source_dir"' EXIT
    git --git-dir="$git_dir" archive "$commit" backend | tar -x -C "$source_dir"
    source_backend="$source_dir/backend"
    compose_file="$source_backend/deployments/$deployment_name/docker-compose.yml"
fi
dockerfile="$source_backend/deployments/$deployment_name/Dockerfile"

counter="$state/$version.$suffix.seq"
last=0
if [[ -f $counter ]]; then
    read -r last < "$counter"
    [[ $last =~ ^[0-9]+$ ]] || die "部署序号文件无效：$counter"
    last=$((10#$last))
fi
tags=$(docker image ls xh-kit-api --format '{{.Tag}}')
while IFS= read -r tag; do
    [[ $tag == "$version".*."$suffix" ]] || continue
    seq=${tag#"$version".}
    seq=${seq%."$suffix"}
    if [[ $seq =~ ^[0-9]+$ ]] && (( 10#$seq > last )); then
        last=$((10#$seq))
    fi
done <<< "$tags"
next=$((last + 1))
printf -v image 'xh-kit-api:%s.%03d.%s' "$version" "$next" "$suffix"
echo "构建 $image（$branch @ ${commit:0:12}）"
docker build --label "org.opencontainers.image.revision=$commit" -f "$dockerfile" -t "$image" "$source_backend"
echo "$next" > "$counter.tmp"
mv -- "$counter.tmp" "$counter"

# 传入本次镜像，并覆盖独立部署目录中旧 Compose 的固定标签。
XH_IMAGE="$image" XH_BUILD_CONTEXT="$source_backend" XH_ENV_FILE="$env_file" docker compose --project-directory "$deployment_dir" --env-file "$env_file" \
    -f "$compose_file" -f - up -d --no-build --pull never --wait kit <<EOF
services:
  kit:
    image: "$image"
EOF
echo "部署完成：$image"
