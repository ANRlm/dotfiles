#!/bin/bash
# Emit registered secondmate routes using FirstMate's registry parser.
set -eu
. "$1/bin/fm-secondmate-registry-lib.sh"
registry="$2/data/secondmates.md"
[[ -e "$registry" ]] || exit 0
while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" == "- "* ]] || continue
    if ! secondmate_registry_parse_line "$line"; then
        echo "Invalid Second Mate registry entry" >&2
        exit 1
    fi
    printf '%s\0%s\0%s\0' "$SECONDMATE_REGISTRY_ID" "$SECONDMATE_REGISTRY_REMOTE" "$SECONDMATE_REGISTRY_HOME"
done < "$registry"
