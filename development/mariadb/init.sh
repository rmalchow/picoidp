# Sourced by the MariaDB image's entrypoint on the first start of an empty volume, after it
# created MARIADB_DATABASE with the server's default collation. Every idp table and database
# uses utf8mb4_nopad_bin (backend/migrations/README.md: exact comparisons, trailing spaces
# included), so the development database is switched to it before anything is created in it.
echo "ALTER DATABASE \`$MARIADB_DATABASE\` CHARACTER SET utf8mb4 COLLATE utf8mb4_nopad_bin;" | docker_process_sql
