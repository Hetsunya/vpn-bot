#!/usr/bin/env bash
# shellcheck source-path=SCRIPTDIR
set +x
set -Eeuo pipefail
export LC_ALL=C
usage() { echo 'Usage: healthcheck.sh [--dry-run|--firewall-only]'; }
(( $# <= 1 )) || { usage >&2; exit 2; }
case ${1:-} in
    --help|-h) usage; exit 0 ;;
    --dry-run) echo 'DRY RUN: check systemd, TLS, UFW, authenticated panel, inbound and Xray listener.'; exit 0 ;;
    --firewall-only|'') ;;
    *) usage >&2; exit 2 ;;
esac
trap 'echo "Node health check failed. Inspect services and deploy/README.md." >&2' ERR
[[ $EUID == 0 && -f /etc/vpn-node/config ]]
# shellcheck source=/dev/null
source /etc/vpn-node/config
: "${controller:?}" "${xray_port:?}" "${panel_port:?}"
# shellcheck source=firewall.sh
source "$(dirname -- "$0")/firewall.sh"
check_firewall_boot
grep -q '^ENABLED=yes' /etc/ufw/ufw.conf
grep -q '^IPV6=yes' /etc/default/ufw
rules=$(ufw status)
grep -q '^Status: active' <<<"$rules"
awk -v p="$panel_port/tcp" -v ip="$controller" '
    $1==p && !done {
        if (++n==1 && $2=="ALLOW" && $NF==ip) ok=1
        if (n==2 && $2=="DENY" && $NF=="Anywhere") done=1
    }
    END {exit !(ok && done)}' <<<"$rules"
for p in 80 "$xray_port"; do
    awk -v p="$p/tcp" '$1==p && $2=="ALLOW" && $NF=="Anywhere" {found=1} END {exit !found}' <<<"$rules"
done
if [[ ${1:-} == --firewall-only ]]; then exit 0; fi
for unit in x-ui vpn-node-renew.timer; do
    systemctl is-active --quiet "$unit"
    systemctl is-enabled --quiet "$unit"
done
[[ $(/usr/local/x-ui/x-ui -v 2>&1) == 3.13.5 ]]
openssl x509 -in /etc/vpn-node/tls/fullchain.pem -checkend 3600 -noout >/dev/null
export name location host panel_port xray_port sni arch
python3 -I "$(dirname -- "$0")/panel.py" check
for _ in {1..30}; do
    if ss -H -lntp "sport = :$xray_port" | grep -q 'xray-linux'; then
        echo 'OK: services enabled, panel TLS and access policy checked, VLESS listener running.'
        exit 0
    fi
    sleep 1
done
echo 'Xray listener unavailable. Check the inbound and port conflicts.' >&2
exit 1
