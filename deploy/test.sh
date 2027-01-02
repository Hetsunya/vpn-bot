#!/usr/bin/env bash
# shellcheck source-path=SCRIPTDIR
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
python3 -B -m unittest -v test_panel test_release_check
# Provider images may mask the boot unit even when ufw status says active.
(
    # shellcheck source=firewall.sh
    source ./firewall.sh
    mock_mode=masked
    active=no
    systemctl() {
        case "$*" in
            'is-enabled ufw.service') echo "$mock_mode"; [[ $mock_mode == enabled ]] ;;
            'unmask ufw.service') mock_mode=disabled ;;
            'enable --now ufw.service') [[ $mock_mode == disabled || $mock_mode == enabled ]] || return 1; mock_mode=enabled; active=yes ;;
            'is-active --quiet ufw.service') [[ $active == yes ]] ;;
            *) return 1 ;;
        esac
    }
    reject check_firewall_boot
    enable_firewall_boot
    enable_firewall_boot
    check_firewall_boot
    active=no
    reject check_firewall_boot
    mock_mode=not-found
    reject enable_firewall_boot
)
