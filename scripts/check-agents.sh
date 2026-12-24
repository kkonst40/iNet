#!/usr/bin/env bash
# Validates AGENTS.md files in the repository:
#   - root AGENTS.md and AGENTS.md in every svc-* directory exist;
#   - every AGENTS.md is at most AGENTS_MAX_FILE_LINES lines;
#   - every section (##..######) is at most AGENTS_MAX_SECTION_LINES lines;
#     trailing blank lines before the next heading are not counted;
#   - relative markdown links point to existing files.
#
# When a limit is exceeded, the fix is to move details into docs/<THEME>.md,
# leave a short summary and a link in AGENTS.md, and NOT delete information.

set -euo pipefail

MAX_FILE_LINES="${AGENTS_MAX_FILE_LINES:-150}"
MAX_SECTION_LINES="${AGENTS_MAX_SECTION_LINES:-40}"

status=0

pass() {
    echo "AGENTS.md check: $*"
}

fail() {
    echo "::error::$*" >&2
    status=1
}

fail_at() {
    local file="$1" line="$2" message="$3"
    echo "::error file=$file,line=$line::$message" >&2
    status=1
}

if [[ ! -f AGENTS.md ]]; then
    fail "Missing root AGENTS.md"
fi

for dir in svc-*; do
    [[ -d "$dir" ]] || continue
    if [[ ! -f "$dir/AGENTS.md" ]]; then
        fail "Missing $dir/AGENTS.md"
    fi
done

mapfile -t files < <(
    find . -name AGENTS.md \
        -not -path './.git/*' \
        -not -path '*/node_modules/*' \
        | sort
)

if [[ ${#files[@]} -eq 0 ]]; then
    fail "No AGENTS.md files found"
fi

for file in "${files[@]}"; do
    # Total size.
    lines=$(awk 'END { print NR + 0 }' "$file")
    if (( lines > MAX_FILE_LINES )); then
        fail_at "$file" 1 "$file has $lines lines (limit $MAX_FILE_LINES). Move details to docs/<THEME>.md, keep a 3-7 line summary and a link; do not delete information."
    fi

    # Section sizes. Output: "<line>\t<length>\t<title>" for oversized sections.
    while IFS=$'\t' read -r start len title; do
        [[ -n "$start" ]] || continue
        fail_at "$file" "$start" "Section \"$title\" in $file has $len lines (limit $MAX_SECTION_LINES). Move details to docs/<THEME>.md, keep a 3-7 line summary and a link; do not delete information."
    done < <(
        awk -v max="$MAX_SECTION_LINES" '
            function close_section(level, end_line,    last, lines_count) {
                if (!(level in start)) {
                    return
                }
                last = end_line - 1
                while (last >= start[level] && line[last] ~ /^[[:space:]]*$/) {
                    last--
                }
                lines_count = (last >= start[level]) ? (last - start[level] + 1) : 0
                if (lines_count > max) {
                    printf "%d\t%d\t%s\n", start[level] + 1, lines_count, title[level]
                }
                delete start[level]
                delete title[level]
            }
            {
                sub(/\r$/, "", $0)
                line[NR] = $0
                if ($0 ~ /^[[:space:]]*(```|~~~)/) {
                    in_fence = !in_fence
                }
                if (!in_fence && $0 ~ /^#{2,6}[[:space:]]+/) {
                    match($0, /^#+/)
                    level = RLENGTH
                    for (l = 6; l >= level; l--) {
                        if (l in start) {
                            close_section(l, NR)
                        }
                    }
                    start[level] = NR
                    title[level] = $0
                    sub(/^#+[[:space:]]+/, "", title[level])
                }
            }
            END {
                for (l = 6; l >= 2; l--) {
                    if (l in start) {
                        close_section(l, NR + 1)
                    }
                }
            }
        ' "$file"
    )

    # Relative links.
    dir=$(dirname "$file")
    while IFS= read -r target; do
        case "$target" in
            http://*|https://*|mailto:*|'#'*) continue ;;
        esac
        target="${target%%#*}"
        [[ -n "$target" ]] || continue
        if [[ ! -e "$dir/$target" ]]; then
            fail_at "$file" 1 "Broken link: $target"
        fi
    done < <(grep -oE '\]\([^)]+\)' "$file" | sed -E 's/^\]\(//; s/\)$//' || true)
done

if (( status == 0 )); then
    pass "${#files[@]} files, links and limits OK (max $MAX_FILE_LINES lines per file, $MAX_SECTION_LINES per section)"
fi

exit "$status"
