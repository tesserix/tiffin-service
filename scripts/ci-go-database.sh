#!/usr/bin/env bash
# The shared workflow starts PostgreSQL. testdb migrates an isolated schema per test.
printf '%s\n' 'TEST_DATABASE_URL=postgres://local:local@localhost:5432/app_test?sslmode=disable'
