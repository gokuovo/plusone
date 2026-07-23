#!/usr/bin/env bash

set -euo pipefail
umask 022

usage() {
	printf '%s\n' \
		'用法：' \
		'  ./scripts/build.sh [系统] [架构]' \
		'' \
		'示例：' \
		'  ./scripts/build.sh' \
		'  ./scripts/build.sh linux amd64' \
		'  ./scripts/build.sh windows amd64' \
		'  ./scripts/build.sh macos arm64'
}

if [[ $# -eq 1 && ( "$1" == "-h" || "$1" == "--help" ) ]]; then
	usage
	exit 0
fi

if [[ $# -gt 2 ]]; then
	usage >&2
	exit 1
fi

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
project_root=$(cd "$script_dir/.." && pwd)
output_dir="$project_root/bin"
config_file="$project_root/conf/config.yaml"

if ! command -v go >/dev/null 2>&1; then
	printf '错误：未找到 go 命令。\n' >&2
	exit 1
fi

app_name=$(awk '
	$1 == "app:" { section = "app"; next }
	/^[^[:space:]#]/ { section = "" }
	section == "app" && $1 == "name:" {
		value = $2
		if (value ~ /^".*"$/) {
			value = substr(value, 2, length(value) - 2)
		}
		print value
		exit
	}
' "$config_file")
if [[ ! "$app_name" =~ ^[A-Za-z][A-Za-z0-9._-]*$ ]]; then
	printf '错误：无法从 conf/config.yaml 读取有效的 app.name。\n' >&2
	exit 1
fi

target_os=${1:-$(go env GOOS)}
target_arch=${2:-$(go env GOARCH)}

case "$target_os" in
	mac | macos) target_os=darwin ;;
	win) target_os=windows ;;
esac

case "$target_arch" in
	x64 | x86_64) target_arch=amd64 ;;
	aarch64) target_arch=arm64 ;;
	x86 | i386 | i686) target_arch=386 ;;
esac

target="$target_os/$target_arch"
if ! go tool dist list | awk -v target="$target" '
	$0 == target { found = 1 }
	END { exit !found }
'; then
	printf '错误：Go 不支持目标平台：%s\n' "$target" >&2
	exit 1
fi

suffix=""
if [[ "$target_os" == "windows" ]]; then
	suffix=".exe"
fi

output_file="$output_dir/$app_name$suffix"
temp_file="$output_dir/.$app_name.$$.tmp"
cgo_enabled=${CGO_ENABLED:-0}

mkdir -p "$output_dir"
cleanup() {
	rm -f "$temp_file"
}
trap cleanup EXIT

cd "$project_root"
GOOS="$target_os" GOARCH="$target_arch" CGO_ENABLED="$cgo_enabled" \
	go build -trimpath -o "$temp_file" ./cmd/server

mv -f "$temp_file" "$output_file"

printf '构建完成：%s（目标=%s，CGO_ENABLED=%s）\n' "$output_file" "$target" "$cgo_enabled"
