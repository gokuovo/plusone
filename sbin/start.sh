#!/usr/bin/env bash

set -euo pipefail
umask 027

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
project_root=$(cd "$script_dir/.." && pwd)
cd "$project_root"

app_config=${APP_CONFIG:-"$project_root/conf/config.yaml"}
pid_file=${APP_PID_FILE:-"$project_root/tmp/server.pid"}
console_log=${APP_STDOUT_LOG:-"$project_root/logs/server-console.log"}
start_wait_seconds=${APP_START_WAIT_SECONDS:-15}
stop_timeout=${APP_STOP_TIMEOUT:-35}
health_url=${APP_HEALTH_URL:-}

if [[ ! "$start_wait_seconds" =~ ^[1-9][0-9]*$ ]]; then
	printf '错误：APP_START_WAIT_SECONDS 必须是正整数。\n' >&2
	exit 1
fi

if [[ ! "$stop_timeout" =~ ^[1-9][0-9]*$ ]]; then
	printf '错误：APP_STOP_TIMEOUT 必须是正整数。\n' >&2
	exit 1
fi

if [[ ! -f "$app_config" || ! -r "$app_config" ]]; then
	printf '错误：配置文件不存在或不可读：%s\n' "$app_config" >&2
	exit 1
fi

if [[ -n ${APP_BIN:-} ]]; then
	app_bin=$APP_BIN
else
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

if [[ ! -f "$app_bin" || ! -x "$app_bin" ]]; then
	printf '错误：服务二进制不存在或不可执行：%s\n' "$app_bin" >&2
	printf '请先执行：./scripts/build.sh\n' >&2
	exit 1
fi

process_exists() {
	local pid=$1
	local found
	if kill -0 "$pid" 2>/dev/null; then
		return 0
	fi
	found=$(ps -ww -p "$pid" -o pid= 2>/dev/null) || return 1
	[[ "$found" =~ [0-9] ]]
}

process_matches() {
	local pid=$1
	local command
	command=$(ps -ww -p "$pid" -o command= 2>/dev/null) || return 1
	[[ "$command" == "$expected_command" ]]
}

if [[ -L "$pid_file" ]]; then
	printf '错误：PID 文件不能是符号链接：%s\n' "$pid_file" >&2
	exit 1
fi

mkdir -p "$(dirname "$pid_file")" "$(dirname "$console_log")"
lock_dir="$pid_file.lock"
recovery_dir="$lock_dir.recover"
if [[ -L "$lock_dir" || -L "$recovery_dir" ]]; then
	printf '错误：生命周期锁不能是符号链接。\n' >&2
	exit 1
fi
lock_acquired=0
pid_temp=""
cleanup() {
	if [[ -n "$pid_temp" ]]; then
		rm -f "$pid_temp"
	fi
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

if [[ -f "$pid_file" ]]; then
	pid=$(sed -n '1p' "$pid_file")
	if [[ "$pid" =~ ^[1-9][0-9]*$ ]] && ((pid > 1)) && process_exists "$pid"; then
		if process_matches "$pid"; then
			printf '服务已在运行，PID：%s\n' "$pid"
			exit 0
		fi
		printf '错误：PID 文件指向其他进程，拒绝启动：%s\n' "$pid_file" >&2
		exit 1
	fi
	printf '清理失效的 PID 文件：%s\n' "$pid_file"
	rm -f "$pid_file"
fi

if [[ -z "$health_url" ]]; then
	app_port=$(awk '
		$1 == "app:" { section = "app"; next }
		/^[^[:space:]#]/ { section = "" }
		section == "app" && $1 == "port:" {
			value = $2
			gsub(/^"|"$/, "", value)
			print value
			exit
		}
	' "$app_config")
	if [[ "$app_port" =~ ^[1-9][0-9]*$ ]] && ((app_port <= 65535)); then
		health_url="http://127.0.0.1:$app_port/api/health"
	fi
fi

health_check_enabled=0
if [[ -n "$health_url" ]] && command -v curl >/dev/null 2>&1; then
	health_check_enabled=1
fi

nohup "$app_bin" -config "$app_config" >>"$console_log" 2>&1 </dev/null &
pid=$!
pid_temp="$pid_file.$$"
printf '%s\n' "$pid" >"$pid_temp"
mv "$pid_temp" "$pid_file"
pid_temp=""

ready=0
for ((elapsed = 0; elapsed < start_wait_seconds; elapsed++)); do
	sleep 1
	if ! kill -0 "$pid" 2>/dev/null; then
		if [[ $(sed -n '1p' "$pid_file" 2>/dev/null || true) == "$pid" ]]; then
			rm -f "$pid_file"
		fi
		printf '错误：服务启动失败，详情请查看：%s\n' "$console_log" >&2
		exit 1
	fi
	if [[ $health_check_enabled -eq 1 ]] &&
		curl --noproxy '*' --fail --silent --max-time 1 "$health_url" >/dev/null 2>&1; then
		ready=1
		break
	fi
done

if [[ $health_check_enabled -eq 1 && $ready -eq 0 ]]; then
	printf '错误：服务健康检查在 %s 秒内未通过：%s\n' "$start_wait_seconds" "$health_url" >&2
	if process_matches "$pid"; then
		kill -TERM "$pid" 2>/dev/null || true
		for ((elapsed = 0; elapsed < stop_timeout; elapsed++)); do
			sleep 1
			if ! kill -0 "$pid" 2>/dev/null || ! process_matches "$pid"; then
				break
			fi
		done
		if kill -0 "$pid" 2>/dev/null && process_matches "$pid"; then
			kill -KILL "$pid" 2>/dev/null || true
		fi
	fi
	if [[ $(sed -n '1p' "$pid_file" 2>/dev/null || true) == "$pid" ]]; then
		rm -f "$pid_file"
	fi
	exit 1
fi

printf '服务启动成功，PID：%s\n' "$pid"
if [[ $ready -eq 1 ]]; then
	printf '健康检查：%s\n' "$health_url"
fi
printf '控制台日志：%s\n' "$console_log"
