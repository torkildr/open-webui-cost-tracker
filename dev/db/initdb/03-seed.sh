#!/bin/sh
# Seed pretend data on first database init. Set MOCK_SEED=0 to start empty.
set -eu

if [ "${MOCK_SEED:-1}" = "0" ]; then
	echo "mock: seeding disabled (MOCK_SEED=0)"
	exit 0
fi

psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c \
	"SELECT mock.seed(p_days => ${MOCK_SEED_DAYS:-90}, p_users => ${MOCK_SEED_USERS:-12}, p_per_day => ${MOCK_SEED_PER_DAY:-120}) AS assistant_messages;"
