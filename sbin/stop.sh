#!/usr/bin/env bash

set -euo pipefail
umask 027

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
project_root=$(cd "$script_dir/.." && pwd)
cd "$project_root"

app_config=${APP_CONFIG:-"$project_root/conf/config.yaml"}
pid_file=${APP_PID_FILE:-"$project_root/tmp/server.pid"}
stop_timeout=${APP_STOP_TIMEOUT:-35}

if [[ ! "$stop_timeout" =~ ^[1-9][0-9]*$ ]]; then
	printf '错误：APP_STOP_TIMEOUT 必须是正整数。\n' >&2
	exit 1
fi

if [[ -L "$pid_file" ]]; then
	printf '错误：PID 文件不能是符号链接：%s\n' "$pid_file" >&2
	exit 1
fi

process_exists() {
	local target_pid=$1
	local found
	if kill -0 "$target_pid" 2>/dev/null; then
		return 0
	fi
	found=$(ps -ww -p "$target_pid" -o pid= 2>/dev/null) || return 1
	[[ "$found" =~ [0-9] ]]
}

mkdir -p "$(dirname "$pid_file")"
lock_dir="$pid_file.lock"
recovery_dir="$lock_dir.recover"
if [[ -L "$lock_dir" || -L "$recovery_dir" ]]; then
	printf '错误：生命周期锁不能是符号链接。\n' >&2
	exit 1
fi
lock_acquired=0
cleanup() {
	if [[ $lock_acquired -eq 1 ]] &&
		[[ $(sed -n '1p' "$lock_dir/owner" 2>/dev/null || true) == "$$" ]]; then
		rm -f "$lock_dir/owner"
		rmdir "$lock_dir" 2>/dev/null || true
	fi
}
trap cleanup EXIT

acquire_lock() {
	local owner
	local current_owner
	if mkdir "$lock_dir" 2>/dev/null; then
		if ! printf '%s\n' "$$" >"$lock_dir/owner"; then
			rmdir "$lock_dir" 2>/dev/null || true
			return 1
		fi
		lock_acquired=1
		return 0
	fi

	owner=$(sed -n '1p' "$lock_dir/owner" 2>/dev/null || true)
	if [[ ! "$owner" =~ ^[1-9][0-9]*$ ]]; then
		printf '错误：生命周期锁无有效持有者，请确认后删除：%s\n' "$lock_dir" >&2
		return 1
	fi
	if process_exists "$owner"; then
		printf '错误：已有启动或停止操作正在执行，PID：%s\n' "$owner" >&2
		return 1
	fi
	if ! mkdir "$recovery_dir" 2>/dev/null; then
		printf '错误：已有生命周期锁回收操作正在执行。\n' >&2
		return 1
	fi
	current_owner=$(sed -n '1p' "$lock_dir/owner" 2>/dev/null || true)
	if [[ "$current_owner" != "$owner" ]] || process_exists "$current_owner"; then
		rmdir "$recovery_dir" 2>/dev/null || true
		printf '错误：生命周期锁状态已变化，请重试。\n' >&2
		return 1
	fi
	if ! rm -f "$lock_dir/owner" || ! rmdir "$lock_dir" || ! mkdir "$lock_dir"; then
		rmdir "$recovery_dir" 2>/dev/null || true
		printf '错误：无法回收失效的生命周期锁：%s\n' "$lock_dir" >&2
		return 1
	fi
	if ! printf '%s\n' "$$" >"$lock_dir/owner"; then
		rmdir "$lock_dir" 2>/dev/null || true
		rmdir "$recovery_dir" 2>/dev/null || true
		return 1
	fi
	lock_acquired=1
	rmdir "$recovery_dir" 2>/dev/null || true
}

if ! acquire_lock; then
	exit 1
fi

if [[ ! -f "$pid_file" ]]; then
	printf '服务未运行：未找到 PID 文件。\n'
	exit 0
fi

pid=$(sed -n '1p' "$pid_file")
if [[ ! "$pid" =~ ^[1-9][0-9]*$ ]] || ((pid <= 1)); then
	printf '清理无效的 PID 文件：%s\n' "$pid_file"
	rm -f "$pid_file"
	exit 0
fi

if [[ -n ${APP_BIN:-} ]]; then
	app_bin=$APP_BIN
else
	if [[ ! -f "$app_config" || ! -r "$app_config" ]]; then
		printf '错误：配置文件不存在或不可读：%s\n' "$app_config" >&2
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
	' "$app_config")
	if [[ ! "$app_name" =~ ^[A-Za-z][A-Za-z0-9._-]*$ ]]; then
		printf '错误：无法从配置文件读取有效的 app.name。\n' >&2
		exit 1
	fi
	app_bin="$project_root/bin/$app_name"
fi
expected_command="$app_bin -config $app_config"

process_matches() {
	local command
	command=$(ps -ww -p "$pid" -o command= 2>/dev/null) || return 1
	[[ "$command" == "$expected_command" ]]
}

remove_pid_file() {
	if [[ $(sed -n '1p' "$pid_file" 2>/dev/null || true) == "$pid" ]]; then
		rm -f "$pid_file"
	fi
}

if ! process_exists "$pid"; then
	remove_pid_file
	printf '服务未运行，已清理失效的 PID 文件。\n'
	exit 0
fi

if ! process_matches; then
	printf '错误：PID %s 不属于当前服务，拒绝停止。\n' "$pid" >&2
	exit 1
fi

printf '正在停止服务，PID：%s\n' "$pid"
if ! kill -TERM "$pid" 2>/dev/null; then
	if ! kill -0 "$pid" 2>/dev/null; then
		remove_pid_file
		printf '服务已停止。\n'
		exit 0
	fi
	printf '错误：无法向 PID %s 发送 SIGTERM。\n' "$pid" >&2
	exit 1
fi

for ((elapsed = 0; elapsed < stop_timeout; elapsed++)); do
	sleep 1
	if ! kill -0 "$pid" 2>/dev/null || ! process_matches; then
		remove_pid_file
		printf '服务已停止。\n'
		exit 0
	fi
done

if ! process_matches; then
	remove_pid_file
	printf '服务已停止。\n'
	exit 0
fi

printf '警告：优雅退出等待 %s 秒后超时，正在强制停止。\n' "$stop_timeout" >&2
if ! kill -KILL "$pid" 2>/dev/null; then
	printf '错误：无法向 PID %s 发送 SIGKILL。\n' "$pid" >&2
	exit 1
fi

for ((elapsed = 0; elapsed < 5; elapsed++)); do
	sleep 1
	if ! kill -0 "$pid" 2>/dev/null || ! process_matches; then
		remove_pid_file
		printf '服务已强制停止。\n'
		exit 0
	fi
done

printf '错误：服务进程仍未退出，PID：%s\n' "$pid" >&2
exit 1
