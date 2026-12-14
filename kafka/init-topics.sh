#!/usr/bin/env bash
# Creates the Kafka topics declared in topics.txt. Runs inside the
# kafka-init container (apache/kafka image) as an idempotent one-shot job.
#
# The file format is documented in topics.txt; unknown extra fields are
# ignored, comments and empty lines are skipped.

set -euo pipefail

BOOTSTRAP="${KAFKA_BOOTSTRAP_SERVER:-kafka:29092}"
TOPICS_FILE="${KAFKA_TOPICS_FILE:-/kafka-setup/topics.txt}"
KAFKA_TOPICS_SH="/opt/kafka/bin/kafka-topics.sh"

if [[ ! -f "$TOPICS_FILE" ]]; then
    echo "topics file not found: $TOPICS_FILE" >&2
    exit 1
fi

while read -r name partitions replication _extra; do
    if [[ -z "$name" || "$name" == \#* ]]; then
        continue
    fi

    if [[ -z "$partitions" || -z "$replication" ]]; then
        echo "invalid topics file line: '$name $partitions $replication'" >&2
        exit 1
    fi

    echo "creating topic '$name' (partitions=$partitions, replication-factor=$replication)"

    "$KAFKA_TOPICS_SH" \
        --bootstrap-server "$BOOTSTRAP" \
        --create \
        --if-not-exists \
        --topic "$name" \
        --partitions "$partitions" \
        --replication-factor "$replication"
done < "$TOPICS_FILE"

echo "all topics from $TOPICS_FILE are in place"
