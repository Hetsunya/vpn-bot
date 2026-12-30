#!/usr/bin/env bash
# Installed as a root-only systemd oneshot by bootstrap-node.sh.
set +x
set -Eeuo pipefail
umask 077
cd /etc/vpn-node
exec 8>renew.lock
flock -n 8 || exit 1
# shellcheck source=/dev/null
source ./config
: "${host:?}" "${public_ip:?}" "${email?}"
trap 'echo "Panel certificate check failed. Check public DNS, TCP 80, clock, CA limits and deploy/README.md." >&2' ERR
args=(run --path /etc/vpn-node/acme --cert.name panel --server letsencrypt --domains "$host" --accept-tos --http --key-type EC384)
identity=(-verify_hostname "$host")
if [[ $host == "$public_ip" ]]; then
    args+=(--profile shortlived)
    identity=(-verify_ip "$host")
fi
LEGO_EMAIL="$email" ./lego "${args[@]}" </dev/null >/dev/null 2>&1
crt=acme/certificates/panel.crt
key=acme/certificates/panel.key
openssl verify "${identity[@]}" -untrusted "$crt" "$crt" >/dev/null
openssl x509 -in "$crt" -noout -checkend 3600 >/dev/null
pub=$(openssl x509 -in "$crt" -pubkey -noout)
[[ -n $pub && $pub == "$(openssl pkey -in "$key" -pubout)" ]]
if ! cmp -s "$crt" tls/fullchain.pem || ! cmp -s "$key" tls/privkey.pem; then
    next=$(mktemp -d tls.XXXXXXXX)
    install -m 600 "$crt" "$next/fullchain.pem"
    install -m 600 "$key" "$next/privkey.pem"
    touch reload-pending
    ln -sfn "$next" tls.next
    mv -Tf tls.next tls
fi
if [[ -f reload-pending ]]; then
    if systemctl is-active --quiet x-ui; then systemctl restart x-ui; fi
    rm reload-pending
fi
