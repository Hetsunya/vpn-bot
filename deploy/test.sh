#!/usr/bin/env bash
# Safe for CI and developer machines. Never enter a live host setup path.
set -euo pipefail
cd -- "$(dirname -- "$0")"
for file in ./*.sh; do bash -n "$file"; done
reject() {
    if "$@" >/dev/null 2>&1; then echo 'Unexpected CLI success' >&2; exit 1; fi
}
cmd=(bash bootstrap-node.sh --dry-run --name edge-01 --location 'Test Region' --controller-ip 192.0.2.1)
one=$("${cmd[@]}")
[[ $one == *'auto-IPv4'* && $one == *'3.13.5'* && $one == "$("${cmd[@]}")" ]]
two=$("${cmd[@]}" --public-ip 192.0.2.2 --domain panel.example.org --panel-port 2443 --ssh-port 2222 --swap-size 0)
[[ $two == *'panel.example.org:2443'* ]]
reject bash bootstrap-node.sh --dry-run
reject "${cmd[@]}" --xray-port 2053
reject "${cmd[@]}" --panel-port 65536
reject "${cmd[@]}" --xray-port 08
reject "${cmd[@]}" --controller-ip 10.0.0.256
reject "${cmd[@]}" --domain 'https://invalid/'
reject "${cmd[@]}" --reality-sni 'name;false'
reject "${cmd[@]}" --public-ip 127.0.0.1
reject "${cmd[@]}" --swap-size 1TB
reject "${cmd[@]}" --ssh-port 443
reject "${cmd[@]}" --name '../../escape'
reject "${cmd[@]}" --unknown value
reject "${cmd[@]}" --location
bash healthcheck.sh --dry-run
reject bash healthcheck.sh --invalid
reject bash register-node.sh --dry-run
python3 -B -m unittest -v test_panel
