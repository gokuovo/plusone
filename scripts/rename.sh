#!/usr/bin/env bash

set -euo pipefail

usage() {
	printf '%s\n' \
		'用法：' \
		'  ./scripts/rename.sh <新 Go module> [新应用名]' \
		'' \
		'示例：' \
		'  ./scripts/rename.sh orders' \
		'  ./scripts/rename.sh github.com/acme/orders orders'
}

if [[ $# -eq 1 && ( "$1" == "-h" || "$1" == "--help" ) ]]; then
	usage
	exit 0
fi

if [[ $# -lt 1 || $# -gt 2 ]]; then
	usage >&2
	exit 1
fi

new_module=$1
new_app_name=${2:-${new_module##*/}}

if [[ ! "$new_module" =~ ^[A-Za-z0-9][A-Za-z0-9._~/-]*$ ]] ||
	[[ "$new_module" == */ || "$new_module" == *//* ]]; then
	printf '错误：Go module 格式不合法：%s\n' "$new_module" >&2
	exit 1
fi

if [[ ! "$new_app_name" =~ ^[A-Za-z][A-Za-z0-9._-]*$ ]]; then
	printf '错误：应用名必须以字母开头，且只能包含字母、数字、点、下划线和连字符。\n' >&2
	exit 1
fi

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
project_root=$(cd "$script_dir/.." && pwd)
go_mod="$project_root/go.mod"
config_file="$project_root/conf/config.yaml"

if [[ ! -f "$go_mod" || ! -f "$config_file" ]]; then
	printf '错误：未在脚本上级目录找到 go.mod 和 conf/config.yaml。\n' >&2
	exit 1
fi

if ! command -v go >/dev/null 2>&1; then
	printf '错误：未找到 go 命令，无法校验新的 module。\n' >&2
	exit 1
fi

old_module=$(awk '$1 == "module" { print $2; exit }' "$go_mod")
if [[ -z "$old_module" ]]; then
	printf '错误：无法从 go.mod 读取当前 module。\n' >&2
	exit 1
fi

if [[ ! "$old_module" =~ ^[A-Za-z0-9][A-Za-z0-9._~/-]*$ ]]; then
	printf '错误：当前 Go module 包含脚本不支持的字符：%s\n' "$old_module" >&2
	exit 1
fi

old_app_name=$(awk '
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

old_database=$(awk '
	$1 == "mysql:" { section = "mysql"; next }
	/^[^[:space:]#]/ { section = "" }
	section == "mysql" && $1 == "database:" {
		value = $2
		if (value ~ /^".*"$/) {
			value = substr(value, 2, length(value) - 2)
		}
		print value
		exit
	}
' "$config_file")

if [[ -z "$old_app_name" || -z "$old_database" ]]; then
	printf '错误：无法从 conf/config.yaml 读取 app.name 或 mysql.database。\n' >&2
	exit 1
fi

if [[ ! "$old_app_name" =~ ^[A-Za-z][A-Za-z0-9._-]*$ ]]; then
	printf '错误：当前 app.name 不是脚本支持的简单名称：%s\n' "$old_app_name" >&2
	exit 1
fi

if [[ ! "$old_database" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*$ ]]; then
	printf '错误：当前 mysql.database 不是脚本支持的简单名称：%s\n' "$old_database" >&2
	exit 1
fi

temp_dir=$(mktemp -d "${TMPDIR:-/tmp}/rename-project.XXXXXX")
cleanup() {
	rm -rf "$temp_dir"
}
trap cleanup EXIT

cp "$go_mod" "$temp_dir/go.mod"
if ! go mod edit -module="$new_module" "$temp_dir/go.mod"; then
	printf '错误：Go module 格式不合法：%s\n' "$new_module" >&2
	exit 1
fi

update_database=0
if [[ "$old_database" == "$old_app_name" ]]; then
	update_database=1
fi

if [[ "$old_app_name" == "$new_app_name" ]]; then
	cp "$config_file" "$temp_dir/config.yaml"
else
	awk -v app_name="$new_app_name" -v update_database="$update_database" '
		$1 == "app:" { section = "app" }
		$1 == "mysql:" { section = "mysql" }
		/^[^[:space:]#]/ && $1 != "app:" && $1 != "mysql:" { section = "" }
		section == "app" && $1 == "name:" {
			sub(/name:[[:space:]]*[^[:space:]#]+/, "name: \"" app_name "\"")
		}
		section == "mysql" && update_database == 1 && $1 == "database:" {
			sub(/database:[[:space:]]*[^[:space:]#]+/, "database: \"" app_name "\"")
		}
		{ print }
	' "$config_file" >"$temp_dir/config.yaml"
fi

source_files=()
source_temps=()
old_module_pattern=$(printf '%s' "$old_module" | sed 's/[.]/\\./g')
source_index=0

while IFS= read -r -d '' source_file; do
	if ! grep -Fq "\"$old_module/" "$source_file"; then
		continue
	fi

	source_temp="$temp_dir/source-$source_index.go"
	sed "s|\"$old_module_pattern/|\"$new_module/|g" "$source_file" >"$source_temp"
	source_files+=("$source_file")
	source_temps+=("$source_temp")
	source_index=$((source_index + 1))
done < <(find "$project_root" \
	-type d \( -name .git -o -name vendor -o -name node_modules \) -prune -o \
	-type f -name '*.go' -print0)

for source_file in "${source_files[@]}"; do
	if [[ ! -w "$source_file" ]]; then
		printf '错误：文件不可写：%s\n' "$source_file" >&2
		exit 1
	fi
done

if [[ ! -w "$go_mod" || ! -w "$config_file" ]]; then
	printf '错误：go.mod 或 conf/config.yaml 不可写。\n' >&2
	exit 1
fi

changed_files=0

if ! cmp -s "$temp_dir/go.mod" "$go_mod"; then
	cp "$temp_dir/go.mod" "$go_mod"
	changed_files=$((changed_files + 1))
fi

for ((i = 0; i < ${#source_files[@]}; i++)); do
	if cmp -s "${source_temps[$i]}" "${source_files[$i]}"; then
		continue
	fi
	cp "${source_temps[$i]}" "${source_files[$i]}"
	changed_files=$((changed_files + 1))
done

if ! cmp -s "$temp_dir/config.yaml" "$config_file"; then
	cp "$temp_dir/config.yaml" "$config_file"
	changed_files=$((changed_files + 1))
fi

if [[ "$old_module" != "$new_module" ]]; then
	for source_file in "${source_files[@]}"; do
		if grep -Fq "\"$old_module/" "$source_file"; then
			printf '错误：旧 module 仍残留在文件中：%s\n' "$source_file" >&2
			exit 1
		fi
	done
fi

if [[ $changed_files -eq 0 ]]; then
	printf '名称未变化，无需修改。\n'
	exit 0
fi

printf 'Go module：%s -> %s\n' "$old_module" "$new_module"
printf '应用名：%s -> %s\n' "$old_app_name" "$new_app_name"
if [[ $update_database -eq 1 ]]; then
	printf '默认数据库名：%s -> %s\n' "$old_database" "$new_app_name"
else
	printf '数据库名已定制，保持为：%s\n' "$old_database"
fi
printf '已更新 %d 个文件；项目目录名未修改。\n' "$changed_files"
