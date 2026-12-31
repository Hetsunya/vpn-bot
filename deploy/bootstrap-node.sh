#!/usr/bin/env bash
# shellcheck source-path=SCRIPTDIR
set +x
set -Eeuo pipefail
umask 077
export LC_ALL=C
cd -- "$(dirname -- "$0")"
state=/etc/vpn-node
home=/usr/local/x-ui
unit=/etc/systemd/system/x-ui.service
stage='argument validation'
fail() { printf 'ERROR: %s\n' "$1" >&2; exit 1; }
trap 'fail "Failed during $stage. Fix the cause and rerun with identical arguments. See deploy/README.md."' ERR

usage() {
    cat <<'USAGE'
Usage: bootstrap-node.sh --name NAME --location TEXT --controller-ip IPV4
       [--public-ip IPV4] [--domain DNS] [--xray-port 443] [--panel-port 2053]
       [--reality-sni DNS] [--swap-size 0|1G|2G|4G] [--ssh-port PORT]
       [--email CONTACT] [--accept-tos] [--dry-run]
Live installation requires root and acceptance of the Let's Encrypt terms.
USAGE
}
name='' location='' controller='' public_ip='' domain='' email='' ssh_port=''
xray_port=443 panel_port=2053 swap_size=1G sni=www.microsoft.com dry=false accept=false
while (($#)); do
    case $1 in
        --help|-h) usage; exit 0 ;;
        --dry-run) dry=true; shift; continue ;;
        --accept-tos) accept=true; shift; continue ;;
    esac
    [[ $# -ge 2 && -n $2 && $2 != -* ]] || fail "Missing value or unknown option. Use --help."
    case $1 in
        --name) name=$2 ;;
        --location) location=$2 ;;
        --controller-ip) controller=$2 ;;
        --public-ip) public_ip=$2 ;;
        --domain) domain=$2 ;;
        --email) email=$2 ;;
        --panel-port) panel_port=$2 ;;
        --xray-port) xray_port=$2 ;;
        --ssh-port) ssh_port=$2 ;;
        --swap-size) swap_size=$2 ;;
        --reality-sni) sni=$2 ;;
        *) fail 'Unknown option. Use --help.' ;;
    esac
    shift 2
done
ip_ok() {
    local part
    [[ $1 =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]] || return 1
    for part in ${1//./ }; do
        [[ $part =~ ^(0|[1-9][0-9]*)$ ]] && ((part < 256)) || return 1
    done
    [[ $1 != 0.* && $1 != 127.* && ${1%%.*} -lt 224 ]]
}
port_ok() { [[ $1 =~ ^[1-9][0-9]{0,4}$ ]] && (( $1 <= 65535 )); }
dns_ok() {
    ((${#1} <= 253)) && [[ $1 =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$ ]]
}
[[ $name =~ ^[a-z0-9][a-z0-9-]{0,47}$ ]] || fail 'Invalid or missing --name.'
[[ $location =~ ^[[:alnum:]][[:alnum:].,\ -]{0,63}$ ]] || fail 'Invalid or missing --location.'
ip_ok "$controller" || fail 'Supply an IPv4 address for --controller-ip.'
[[ -z $public_ip ]] || ip_ok "$public_ip" || fail 'Invalid --public-ip.'
[[ -z $domain ]] || dns_ok "$domain" || fail 'Invalid --domain. Use lowercase DNS.'
dns_ok "$sni" || fail 'Invalid --reality-sni.'
[[ -z $email || $email =~ ^[A-Za-z0-9._+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$ ]] || fail 'Invalid --email.'
[[ $swap_size =~ ^(0|[124]G)$ ]] || fail 'Invalid --swap-size.'
for port in "$panel_port" "$xray_port"; do
    port_ok "$port" && [[ $port != 80 && $port != 22 && $port != 11111 && $port != 62789 ]] || fail 'Invalid or reserved port.'
done
[[ -z $ssh_port ]] || port_ok "$ssh_port" || fail 'Invalid --ssh-port.'
[[ $panel_port != "$xray_port" && $ssh_port != "$panel_port" && $ssh_port != "$xray_port" && $ssh_port != 80 ]] || fail 'Ports conflict.'
case $(uname -m) in
    x86_64)
        arch=amd64
        panel_sha=580cb7efc0e9924b4178216aad043a491cc3fd6ca9020ce2f8db38f1ee883543
        lego_sha=7cc659e72831edb002a772269b8c23eddb258f620ab2b3406bda52ea3223aa24 ;;
    aarch64)
        arch=arm64
        panel_sha=cfee1e8ee0c6bae670e668fdf67145d85abb127bacac2217124eebc111335189
        lego_sha=0332bfe7917da3799c1d0e0cba9e4720bdcb757cd7bd2d25495580079be42999 ;;
    *) fail 'Only amd64 and arm64 are supported.' ;;
esac
summary() {
    printf '%s (%s) | 3x-ui 3.13.5 %s | VLESS TCP REALITY :%s | swap %s\n' "$name" "$location" "$arch" "$xray_port" "$swap_size"
    printf 'Panel HTTPS %s:%s from %s only. HTTP-01 on TCP 80. No master registration.\n' "${domain:-${public_ip:-auto-IPv4}}" "$panel_port" "$controller"
}
if "$dry"; then
    echo 'DRY RUN: validation and plan only. No network, host or secret operations.'
    summary
    exit 0
fi
((EUID == 0)) || fail 'Run with sudo.'
"$accept" || fail 'Read the CA terms and supply --accept-tos to proceed.'
# shellcheck source=/dev/null
. /etc/os-release
case "$ID:$VERSION_ID" in ubuntu:24.04|debian:12) ;; *) fail 'Requires Ubuntu 24.04 or Debian 12.' ;; esac
[[ -d /run/systemd/system ]] || fail 'A systemd VPS is required.'
exec 9>/run/vpn-node-bootstrap.lock
flock -n 9 || fail 'Another bootstrap is running.'
[[ ! -L $state ]] || fail 'Unsafe state directory.'
if [[ ! -f $state/config ]]; then
    [[ ! -e $state ]] || fail 'Partial state found without configuration. Review the installation.'
    for existing in "$home" /etc/x-ui /etc/default/x-ui "$unit" "$unit.d" /usr/bin/x-ui /usr/local/bin/x-ui /etc/systemd/system/vpn-node-renew.{timer,service}; do
        [[ ! -e $existing && ! -L $existing ]] || fail 'Unmanaged installation detected. No adoption or reset. Inspect the host.'
    done
    if systemctl cat x-ui.service &>/dev/null; then fail 'An x-ui unit already exists.'; fi
fi
stage='system packages'
export DEBIAN_FRONTEND=noninteractive
if [[ ! -f $state/installed ]]; then
    apt-get update -qq
    apt-get install -y --no-install-recommends ca-certificates curl tar gzip openssl python3 python3-bcrypt iproute2 ufw util-linux procps >/dev/null
fi
stage='network and identity checks'
if [[ -z $public_ip ]]; then
    public_ip=$(curl --proto '=https' -fsS --max-time 12 https://api.ipify.org) || fail 'IP detection failed. Set --public-ip.'
fi
ip_ok "$public_ip" || fail 'Public IPv4 required.'
host=${domain:-$public_ip}
python3 -I panel.py preflight "$public_ip" "$host" "$sni"
install -d -m 700 "$state"
config() {
    local key
    for key in name location controller public_ip host panel_port xray_port swap_size sni arch ssh_port email; do
        printf '%s=%q\n' "$key" "${!key}"
    done
}
if [[ -f $state/config ]]; then
    cmp -s "$state/config" <(config) || fail 'Configuration drift. Restore the original options. No automatic changes.'
else
    config >"$state/config.tmp"
    mv "$state/config.tmp" "$state/config"
fi
protect_panel() {
    # shellcheck source=firewall.sh
    source ./firewall.sh
    grep -q '^ENABLED=yes' /etc/ufw/ufw.conf || fail 'UFW boot rules disabled.'
    enable_firewall_boot
    bash healthcheck.sh --firewall-only
    install -m 700 healthcheck.sh firewall.sh "$state/"
    install -d -m 755 "$unit.d"
    cat >"$unit.d/20-vpn-node-firewall.conf" <<'UNIT'
[Unit]
Requires=ufw.service
After=ufw.service
[Service]
ExecStartPre=/bin/bash /etc/vpn-node/healthcheck.sh --firewall-only
UNIT
    chmod 644 "$unit.d/20-vpn-node-firewall.conf"
    systemctl daemon-reload
}
if [[ -f $state/installed ]]; then
    stage='existing installation verification'
    for path in "$state/admin.json" "$state/node.json" "$state/tls/privkey.pem" /etc/x-ui/x-ui.db "$home/x-ui"; do
        [[ -s $path ]] || fail 'Incomplete managed installation. Restore the matching backup.'
    done
    [[ $("$home/x-ui" -v 2>&1) == 3.13.5 ]] || fail 'Unexpected installed panel version.'
    protect_panel
    systemctl enable --now vpn-node-renew.timer x-ui
    bash healthcheck.sh
    summary
    exit 0
fi

stage='listener checks'
command -v sshd >/dev/null || fail 'Expected OpenSSH server. Verify access before continuing.'
# Ubuntu may use socket activation and a different port from sshd_config.
mapfile -t ssh_ports < <({
    sshd -T | awk '$1=="port"{print $2}'
    ss -H -lntp | awk '/"sshd"/ {sub(/^.*:/,"",$4);print $4}'
    systemctl show ssh.socket -p Listen --value | awk '/\(Stream\)/ {sub(/^.*:/,"",$1); print $1}'
} | sort -u)
if [[ -n ${SSH_CONNECTION:-} ]]; then ssh_ports+=("${SSH_CONNECTION##* }"); fi
if [[ -n $ssh_port ]]; then ssh_ports+=("$ssh_port"); fi
((${#ssh_ports[@]})) || fail 'No SSH port detected. Set --ssh-port.'
for port in "${ssh_ports[@]}"; do
    port_ok "$port" && [[ $port != "$panel_port" && $port != "$xray_port" && $port != 80 ]] || fail 'SSH port conflict.'
done
if ! systemctl is-active -q x-ui; then
    for port in 80 "$panel_port" "$xray_port"; do
        [[ -z $(ss -H -lnt "sport = :$port") ]] || fail "TCP $port is busy."
    done
fi
stage='verified downloads'
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
fetch() {
    curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 --max-time 240 "$1" -o "$tmp/$2"
    printf '%s  %s\n' "$3" "$tmp/$2" | sha256sum --check --status || fail 'Upstream checksum mismatch. Installation stopped.'
}
if [[ ! -f $state/binaries ]]; then
    fetch "https://github.com/MHSanaei/3x-ui/releases/download/v3.13.5/x-ui-linux-$arch.tar.gz" panel "$panel_sha"
    fetch "https://github.com/go-acme/lego/releases/download/v5.10.3/lego_v5.10.3_linux_$arch.tar.gz" lego "$lego_sha"
    tar --no-same-owner -xzf "$tmp/panel" -C "$tmp"
    tar --no-same-owner -xzf "$tmp/lego" -C "$tmp" lego
    [[ ! -e $home ]] || fail 'Partial install directory already exists. Inspect before resuming.'
    install -d -m 755 "$home/bin"
    install -m 755 "$tmp/x-ui/x-ui" "$home/x-ui"
    install -m 755 "$tmp/x-ui/bin/xray-linux-$arch" "$home/bin/"
    install -m 644 "$tmp/x-ui/bin/"*.dat "$home/bin/"
    install -m 644 "$tmp/x-ui/x-ui.service.debian" "$unit"
    install -m 700 "$tmp/lego" "$state/lego"
    touch "$state/binaries"
fi
[[ $("$home/x-ui" -v 2>&1) == 3.13.5 ]] || fail 'Unexpected panel binary.'
stage='swap'
if [[ $swap_size != 0 ]]; then
    file=/vpn-node.swap
    if [[ ! -e $file && ! -L $file ]] && (( $(awk '/^SwapTotal:/ {print $2}' /proc/meminfo) == 0 )); then
        dd if=/dev/zero of="$file" bs=1M count="$((${swap_size%G} * 1024))" status=none conv=excl
        chmod 600 "$file"
        mkswap "$file" >/dev/null
        touch "$state/swap"
    fi
    if [[ -f $state/swap ]]; then
        grep -q "^$file " /proc/swaps || swapon "$file"
        grep -q "^${file}[[:space:]]" /etc/fstab || printf '\n%s none swap sw 0 0\n' "$file" >> /etc/fstab
    elif [[ -e $file ]]; then
        fail 'Unmanaged swap file. Check /vpn-node.swap before retrying.'
    fi
fi
stage='firewall'
grep -q '^IPV6=yes' /etc/default/ufw || fail 'UFW must protect IPv6 as well as IPv4.'
grep -q '^DEFAULT_INPUT_POLICY="DROP"' /etc/default/ufw || fail 'Expected UFW default deny incoming. Review firewall.'
firewall=$(ufw status)
if ! grep -q '^Status: active' <<<"$firewall"; then
    for port in "${ssh_ports[@]}"; do ufw allow "$port/tcp" >/dev/null; done
fi
ufw allow 80/tcp >/dev/null
ufw allow "$xray_port/tcp" >/dev/null
ufw prepend deny "$panel_port/tcp" >/dev/null
ufw prepend allow proto tcp from "$controller" to any port "$panel_port" >/dev/null
ufw --force enable >/dev/null
protect_panel
stage='certificate and systemd services'
install -m 700 renew.sh "$state/renew.sh"
cat >/etc/systemd/system/vpn-node-renew.service <<'UNIT'
[Unit]
Description=Renew VPN node panel TLS
After=network-online.target
Wants=network-online.target
[Service]
Type=oneshot
ExecStart=/etc/vpn-node/renew.sh
UNIT
cat >/etc/systemd/system/vpn-node-renew.timer <<'UNIT'
[Unit]
Description=Check VPN node certificate hourly
[Timer]
OnBootSec=5min
OnCalendar=hourly
RandomizedDelaySec=10min
Persistent=true
[Install]
WantedBy=timers.target
UNIT
chmod 644 /etc/systemd/system/vpn-node-renew.{service,timer}
systemctl daemon-reload
"$state/renew.sh"
systemctl enable --now vpn-node-renew.timer
stage='new panel initialization'
export name location host panel_port xray_port sni arch
python3 -I panel.py init
systemctl enable --now x-ui
stage='authenticated inbound installation'
python3 -I panel.py provision
bash healthcheck.sh
touch "$state/installed"
summary
