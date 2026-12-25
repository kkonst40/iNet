#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
REPO_ROOT="$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

usage() {
    cat <<'EOF'
Usage:
  ./load/run.sh <seed|smoke|average|stress> [options] [-- extra k6 args...]

Actions:
  seed      Create users, posts, chats and the seed pool for scenarios
  smoke     Quick smoke scenario
  average   Typical load scenario
  stress    Maximum load scenario

Options:
  --base-url URL        Target stand root (default: $BASE_URL or
                        http://localhost:30080, local K8s NodePort)
  --users N             Number of users for seed (default: $SEED_USERS or 300)
  --run-id ID           Seed run id (default: random)
  --seed-id ID          Seed pool id for scenarios (default: latest.json)
  --vus N               VUs for smoke/average
  --duration D          Duration for smoke/average (e.g. 5m, 30s)
  --no-metrics          Disable k6 Prometheus remote write (average/stress)
  --prometheus-url URL  Prometheus remote-write URL (default:
                        $K6_PROMETHEUS_RW_SERVER_URL or
                        http://localhost:30090/api/v1/write, K8s NodePort)
  --                    Pass all remaining arguments to k6
  -h, --help            Show this help

Environment:
  K6                    k6 binary (default: k6)
  BASE_URL              Default for --base-url
  SEED_USERS            Default for --users
  K6_PROMETHEUS_RW_SERVER_URL
                        Default for --prometheus-url

Examples:
  ./load/run.sh seed --base-url http://192.168.1.10:30080 --users 30 --run-id test01
  ./load/run.sh smoke --base-url http://192.168.1.10:30080 --seed-id test01
  ./load/run.sh average --base-url http://192.168.1.10:30080 --seed-id test01 \
      --no-metrics --vus 10 --duration 5m
  ./load/run.sh average --no-metrics -- -e WS_PAIRS=0 -e THINK_MEAN=0.5
EOF
}

die() {
    echo "error: $*" >&2
    exit 2
}

ACTION="${1:-}"
if [ "$#" -gt 0 ]; then
    shift
fi
case "$ACTION" in
    seed|smoke|average|stress) ;;
    help|-h|--help) usage; exit 0 ;;
    '') usage >&2; exit 2 ;;
    *) die "unknown action '$ACTION' (expected: seed, smoke, average or stress)" ;;
esac

BASE_URL="${BASE_URL:-http://localhost:30080}"
USERS="${SEED_USERS:-300}"
RUN_ID=""
SEED_ID=""
VUS=""
DURATION=""
NO_METRICS=0
PROMETHEUS_URL="${K6_PROMETHEUS_RW_SERVER_URL:-http://localhost:30090/api/v1/write}"
K6_BIN="${K6:-k6}"
EXTRA=()
EXTRA_COUNT=0
RUN_ID_SET=0
USERS_SET=0
SEED_ID_SET=0
VUS_SET=0
DURATION_SET=0

while [ "$#" -gt 0 ]; do
    case "$1" in
        --base-url)
            [ "$#" -ge 2 ] || die "--base-url requires a value"
            BASE_URL="$2"; shift 2 ;;
        --base-url=*)
            BASE_URL="${1#*=}"; shift ;;
        --users)
            [ "$#" -ge 2 ] || die "--users requires a value"
            USERS="$2"; USERS_SET=1; shift 2 ;;
        --users=*)
            USERS="${1#*=}"; USERS_SET=1; shift ;;
        --run-id)
            [ "$#" -ge 2 ] || die "--run-id requires a value"
            RUN_ID="$2"; RUN_ID_SET=1; shift 2 ;;
        --run-id=*)
            RUN_ID="${1#*=}"; RUN_ID_SET=1; shift ;;
        --seed-id)
            [ "$#" -ge 2 ] || die "--seed-id requires a value"
            SEED_ID="$2"; SEED_ID_SET=1; shift 2 ;;
        --seed-id=*)
            SEED_ID="${1#*=}"; SEED_ID_SET=1; shift ;;
        --vus)
            [ "$#" -ge 2 ] || die "--vus requires a value"
            VUS="$2"; VUS_SET=1; shift 2 ;;
        --vus=*)
            VUS="${1#*=}"; VUS_SET=1; shift ;;
        --duration)
            [ "$#" -ge 2 ] || die "--duration requires a value"
            DURATION="$2"; DURATION_SET=1; shift 2 ;;
        --duration=*)
            DURATION="${1#*=}"; DURATION_SET=1; shift ;;
        --no-metrics)
            NO_METRICS=1; shift ;;
        --prometheus-url)
            [ "$#" -ge 2 ] || die "--prometheus-url requires a value"
            PROMETHEUS_URL="$2"; shift 2 ;;
        --prometheus-url=*)
            PROMETHEUS_URL="${1#*=}"; shift ;;
        --)
            shift
            while [ "$#" -gt 0 ]; do
                EXTRA+=("$1")
                EXTRA_COUNT=$((EXTRA_COUNT + 1))
                shift
            done ;;
        -h|--help)
            usage; exit 0 ;;
        *)
            die "unknown option '$1' (use --help)" ;;
    esac
done

if [ -z "$BASE_URL" ]; then
    die "--base-url must not be empty"
fi

if [ "$ACTION" = "seed" ]; then
    [ "$SEED_ID_SET" -eq 0 ] || die "--seed-id is only valid for scenario actions"
    [ "$VUS_SET" -eq 0 ] || die "--vus is only valid for smoke/average"
    [ "$DURATION_SET" -eq 0 ] || die "--duration is only valid for smoke/average"
    case "$USERS" in
        ''|*[!0-9]*) die "users must be a positive integer, got: $USERS" ;;
    esac
    [ "$USERS" -gt 0 ] || die "users must be a positive integer, got: $USERS"
else
    [ "$RUN_ID_SET" -eq 0 ] || die "--run-id is only valid for seed"
    [ "$USERS_SET" -eq 0 ] || die "--users is only valid for seed"
    if [ "$ACTION" = "stress" ]; then
        [ "$VUS_SET" -eq 0 ] || die "--vus is not used by stress (use: -- -e MAX_VUS=...)"
        [ "$DURATION_SET" -eq 0 ] || die "--duration is not used by stress (use: -- -e RAMP1=...)"
    fi
    if [ "$VUS_SET" -eq 1 ]; then
        case "$VUS" in
            ''|*[!0-9]*) die "--vus must be a positive integer, got: $VUS" ;;
        esac
        [ "$VUS" -gt 0 ] || die "--vus must be a positive integer, got: $VUS"
    fi
    if [ "$DURATION_SET" -eq 1 ] && [ -z "$DURATION" ]; then
        die "--duration must not be empty"
    fi
fi

if ! command -v "$K6_BIN" >/dev/null 2>&1; then
    echo "error: k6 not found: $K6_BIN (install k6 v2.x or set K6=/path/to/k6)" >&2
    exit 127
fi

ARGS=(run -e "BASE_URL=$BASE_URL")
if [ "$ACTION" = "seed" ]; then
    ARGS+=(-e "USERS=$USERS")
    if [ -n "$RUN_ID" ]; then
        ARGS+=(-e "RUN_ID=$RUN_ID")
    fi
    SCRIPT="load/seed.js"
else
    if [ -n "$SEED_ID" ]; then
        ARGS+=(-e "SEED_ID=$SEED_ID")
    fi
    if [ -n "$VUS" ]; then
        ARGS+=(-e "VUS=$VUS")
    fi
    if [ -n "$DURATION" ]; then
        ARGS+=(-e "DURATION=$DURATION")
    fi
    if { [ "$ACTION" = "average" ] || [ "$ACTION" = "stress" ]; } && [ "$NO_METRICS" -eq 0 ]; then
        ARGS+=(-o experimental-prometheus-rw)
    fi
    SCRIPT="load/scenarios/${ACTION}.js"
fi

if [ "$EXTRA_COUNT" -gt 0 ]; then
    ARGS+=("${EXTRA[@]}")
fi
ARGS+=("$SCRIPT")

export K6_PROMETHEUS_RW_TREND_STATS="${K6_PROMETHEUS_RW_TREND_STATS:-avg,min,med,max,p(95),p(99)}"
export K6_PROMETHEUS_RW_SERVER_URL="$PROMETHEUS_URL"

exec "$K6_BIN" "${ARGS[@]}"
