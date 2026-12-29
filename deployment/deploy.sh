#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

remote=${1:?用法: ./deployment/deploy.sh <SSH主机>}
make build-apiserver
digest=$(shasum -a 256 bin/apiserver | awk '{print $1}')
release=$(ssh "$remote" 'umask 077
mkdir -p /opt/gojxust-backups
mktemp -d /opt/gojxust-backups/$(date +%Y%m%d-%H%M%S)-XXXXXX')
[[ "$release" =~ ^/opt/gojxust-backups/[[:alnum:]-]+$ ]]
echo "发布与备份目录 $release"
rsync -az bin/apiserver deployment/release.py "$remote:$release/"

# SSH 断开时，远端继续完成切换或回滚，结果留在发布目录。
ssh -T "$remote" "cd '$release' || exit 1
nohup python3 -u release.py '$digest' </dev/null >release.log 2>&1
status=\$?
cat release.log
exit \$status"
