#!/bin/zsh -f
# ── Gemini quota ────────────────────────────────────────────────────────
set -uo pipefail
umask 077
zmodload zsh/datetime
cache_dir="$HOME/Library/Caches/agy-cchost"
cache="$cache_dir/gemini.txt"
attempt="$cache_dir/last-attempt"
mkdir -p "$cache_dir" || exit 1

refresh() {
    zmodload zsh/system
    : >> "$cache_dir/refresh.lock" || return 1
    local fd
    zsystem flock -t 0 -f fd "$cache_dir/refresh.lock" || return 0
    (( EPOCHSECONDS - $(stat -f %m "$attempt" 2>/dev/null || print 0) >= 60 )) || return 0
    touch "$attempt" || return 1

    local token tmp
    token="$(/usr/bin/timeout -k 1 3 "$HOME/.local/bin/claudecode-cchost-api-key-helper" </dev/null)" || return 1
    [[ -n "$token" ]] || return 1
    tmp="$(mktemp "$cache_dir/.gemini.XXXXXX")" || return 1
    if printf 'header = "Authorization: Bearer %s"\n' "$token" |
        /usr/bin/curl -q -fsS --max-time 4 -K - https://cchost.ai/v1/usage |
        /usr/bin/jq -er '
            def left: if type == "number" and . >= 0 and . <= 100 then ((100 - .) | round | tostring) + "%" else "--" end;
            .nodes | arrays | map(select(.accountType == "gemini")) | sort_by(.nodeId) | to_entries
            | if length == 0 then "no accounts"
              else .[] | .value.usage as $u
                | "#\(.key + 1) · 5h \($u.fiveHour.utilization | left) · 7d \($u.sevenDay.utilization | left)"
              end
        ' > "$tmp"; then
        mv "$tmp" "$cache"
    else
        /bin/rm "$tmp"
        return 1
    fi
}

if [[ "${1:-}" == --refresh ]]; then
    refresh
    exit $?
fi

if (( EPOCHSECONDS - $(stat -f %m "$attempt" 2>/dev/null || print 0) >= 60 )); then
    "$0" --refresh </dev/null >/dev/null 2>&1 &!
fi
if [[ -s "$cache" ]]; then
    age=$(( EPOCHSECONDS - $(stat -f %m "$cache") ))
    sed -e 's/^cchost Gemini · //' -e 's/^cchost Gemini //' "$cache"
    (( age < 300 )) || print -r -- "cached $(( age / 60 ))m ago"
else
    print -r -- 'quota unavailable'
fi
