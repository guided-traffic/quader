#!/bin/sh
# Run once by the PostgreSQL image when it initialises an empty volume (/docker-entrypoint-initdb.d): Quader's two logins and its database,
# which orders and classifies text like C, as Quader requires. quader owns the database and the schema and is the login of the one-shot
# service migrate; quader_app is the login of the running containers, which the migrations grant what they need and no DDL. Neither is a
# superuser. psql reads the passwords from the files the service init wrote; they never appear on a command line.
set -eu
psql -v ON_ERROR_STOP=1 --username postgres --dbname postgres <<'SQL'
\set owner_password `cat /run/secrets/postgres/quader-password`
\set app_password `cat /run/secrets/postgres/quader-app-password`
CREATE ROLE quader LOGIN PASSWORD :'owner_password';
CREATE ROLE quader_app LOGIN PASSWORD :'app_password';
CREATE DATABASE quader OWNER quader TEMPLATE template0 ENCODING 'UTF8' LOCALE_PROVIDER libc LC_COLLATE 'C' LC_CTYPE 'C';
SQL
