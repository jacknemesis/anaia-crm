#!/usr/bin/env bash
# MySQL de desarrollo con datos dentro del proyecto (.data/mysql), puerto 3307.
set -euo pipefail
cd "$(dirname "$0")/.."
DATA="$PWD/.data/mysql"
SOCK="$PWD/.data/mysql.sock"
mkdir -p "$DATA"
if [ ! -d "$DATA/mysql" ]; then
  mysqld --initialize-insecure --datadir="$DATA" --user="$(whoami)" 2>&1 | tail -2
fi
if ! mysqladmin --socket="$SOCK" -uroot ping >/dev/null 2>&1; then
  mysqld --datadir="$DATA" --port=3307 --socket="$SOCK" --mysqlx=OFF --bind-address=127.0.0.1 \
    --pid-file="$PWD/.data/mysql.pid" --log-error="$PWD/.data/mysql.err" --daemonize
fi
mysql --socket="$SOCK" -uroot -e "
CREATE DATABASE IF NOT EXISTS anaia CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS 'anaia'@'127.0.0.1' IDENTIFIED BY 'anaia';
GRANT ALL ON anaia.* TO 'anaia'@'127.0.0.1';"
echo "MySQL listo en 127.0.0.1:3307 (base anaia, usuario anaia)"
