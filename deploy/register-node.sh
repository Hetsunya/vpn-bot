#!/usr/bin/env bash
set +x
set -euo pipefail
umask 077
usage() { echo 'Usage: register-node.sh --master-file /secure/master.json --node-file /secure/node.json [--dry-run]'; }
master='' node='' mode=register
while (($#)); do
    case $1 in
        --help|-h) usage; exit 0 ;;
        --dry-run) mode=plan; shift; continue ;;
        --master-file|--node-file)
            [[ $# -gt 1 && -n $2 && $2 != -* ]] || { usage >&2; exit 2; }
            if [[ $1 == --master-file ]]; then master=$2; else node=$2; fi
            shift 2 ;;
        *) usage >&2; exit 2 ;;
    esac
done
[[ -n $master && -n $node ]] || { usage >&2; exit 2; }
exec python3 -I "$(dirname -- "$0")/panel.py" "$mode" "$master" "$node"
