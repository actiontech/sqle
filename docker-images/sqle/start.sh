#!/bin/bash

SQLE_BASE="/opt/sqle"
CONF="${SQLE_BASE}/etc/config.yaml"

if grep -q "# sqle-init" ${CONF}; then
    echo "sqle config has been init"
else
    # DMS 配置
    sed -i "s|^    host: 127.0.0.1|    host: ${CB_HOST}|" ${CONF}
    sed -i "s|port: 8978|port: ${CB_PORT}|" ${CONF}
    sed -i "s|admin_user: administrator|admin_user: ${CB_USER}|" ${CONF}
    sed -i "s|admin_password: 123456|admin_password: ${CB_PASSWORD}|" ${CONF}
    sed -i "s|username: root|username: ${MYSQL_USER}|g" ${CONF}
    sed -i "s|^      password: 123|      password: ${MYSQL_PASSWORD}|g" ${CONF}
    sed -i "s|^      host: 127.0.0.1|      host: ${MYSQL_HOST}|g" ${CONF}
    sed -i "s|port: 3306|port: ${MYSQL_PORT}|g" ${CONF}
    sed -i "s|database: dms|database: ${MYSQL_DMS_SCHEMA}|g" ${CONF}
    sed -i "s|path: logs|path: ${SQLE_BASE}\/logs|g" ${CONF}
    # SQLE 配置
    sed -i "s|debug_log: false|debug_log: ${DEBUG}|g" ${CONF}
    sed -i "s|log_path: './logs'|log_path: '${SQLE_BASE}/logs'|g" ${CONF}
    sed -i "s|\.\/plugins|${SQLE_BASE}\/plugins|g" ${CONF}
    sed -i "s|true|${AUTO_MIGRATE_TABLE}|g" ${CONF}
    sed -i "s|mysql_host: '127.0.0.1'|mysql_host: '${MYSQL_HOST}'|g" ${CONF}
    sed -i "s|mysql_port: '3306'|mysql_port: ${MYSQL_PORT}|g" ${CONF}
    sed -i "s|mysql_user: 'root'|mysql_user: '${MYSQL_USER}'|g" ${CONF}
    sed -i "s|mysql_password: 'pass'|mysql_password: '${MYSQL_PASSWORD}'|g" ${CONF}
    sed -i "s|mysql_schema: 'sqle'|mysql_schema: '${MYSQL_SQLE_SCHEMA}'|g" ${CONF}
    
    echo -e "\n # sqle-init; DO NOT EDIT" >> ${CONF}
fi

trim_whitespace() {
    local val="$1"
    val="${val#"${val%%[![:space:]]*}"}"
    val="${val%"${val##*[![:space:]]}"}"
    printf '%s' "${val}"
}

is_stdout_mode() {
    local mode
    mode="$(trim_whitespace "$1" | tr '[:upper:]' '[:lower:]')"
    [ "${mode}" = "stdout" ] || [ "${mode}" = "both" ]
}

resolve_sqle_log_output() {
    local sqle_mode
    sqle_mode="$(trim_whitespace "${SQLE_LOG_OUTPUT:-}")"
    if [ -n "${sqle_mode}" ]; then
        printf '%s' "${sqle_mode}"
    else
        trim_whitespace "${DMS_LOG_OUTPUT:-}"
    fi
}

check_dms_alive() {
    if ! kill -0 "${DMS_PID}" 2>/dev/null; then
        wait "${DMS_PID}"
        local exit_code=$?
        if [ "${exit_code}" -eq 0 ]; then
            exit_code=1
        fi
        echo "dms process exited prematurely with status ${exit_code}" >&2
        exit "${exit_code}"
    fi
}

echo "start sqle server..."
cd ${SQLE_BASE}
# 启动dms
if is_stdout_mode "${DMS_LOG_OUTPUT:-}"; then
    ./bin/dms -conf ${CONF} &
else
    ./bin/dms -conf ${CONF} >> std_dms.log 2>&1 &
fi
DMS_PID=$!
sleep 3
# 检查dms进程是否存在
check_dms_alive
while ! pgrep -x "dms" > /dev/null; do
    check_dms_alive
    sleep 1
done
# 启动sqle
if is_stdout_mode "$(resolve_sqle_log_output)"; then
    exec ./bin/sqled --config ${CONF}
else
    ./bin/sqled --config ${CONF} >> std.log 2>&1
fi
