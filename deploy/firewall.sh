#!/usr/bin/env bash
# Only called on a managed node after the live UFW rules have been applied.
check_firewall_boot() {
    [[ $(systemctl is-enabled ufw.service) == enabled ]] &&
        systemctl is-active --quiet ufw.service
}

enable_firewall_boot() {
    local mode
    mode=$(systemctl is-enabled ufw.service) || true
    case $mode in
        masked|masked-runtime) systemctl unmask ufw.service || return 1 ;;
        disabled|enabled|enabled-runtime) ;;
        *) echo 'Missing or unsupported UFW unit.' >&2; return 1 ;;
    esac
    systemctl enable --now ufw.service || return 1
    check_firewall_boot
}
