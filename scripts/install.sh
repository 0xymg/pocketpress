#!/bin/sh
set -eu

release='__POCKETPRESS_RELEASE__'

die() {
    printf '%s\n' "$*" >&2
    exit 1
}

if [ "${1:-}" = '--help' ]; then
    printf '%s\n' 'Usage: sudo sh install.sh cms.example.com' \
        'Use a fresh Debian or Ubuntu server with the domain pointed at it and ports 80 and 443 open.'
    exit 0
fi

[ "$#" -eq 1 ] || die 'Usage: sudo sh install.sh cms.example.com'
domain=$1
if ! printf '%s\n' "$domain" | LC_ALL=C grep -Eq '^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$'; then
    die 'Enter a domain such as cms.example.com.'
fi
[ "${#domain}" -le 253 ] || die 'The domain is too long.'
case "$domain" in *[!a-zA-Z0-9.-]*) die 'Enter a single domain name.' ;; esac

[ "$(uname -s)" = Linux ] && [ -d /run/systemd/system ] || die 'This installer needs a Linux server running systemd.'
command -v apt-get >/dev/null || die 'This installer needs Debian or Ubuntu.'
[ "$(id -u)" -eq 0 ] || die 'Run the installer with sudo.'
case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) die 'This server is not supported by the installer.' ;;
esac
case "$release" in v[0-9]*) ;; *) die 'Download install.sh from the PocketPress release page.' ;; esac

for path in /usr/local/bin/pocketpress /etc/pocketpress /etc/systemd/system/pocketpress.service /var/lib/pocketpress /etc/caddy; do
    [ ! -e "$path" ] && [ ! -L "$path" ] || die "Existing installation or configuration found at $path."
done
if command -v caddy >/dev/null || systemctl cat caddy.service >/dev/null 2>&1; then
    die 'An existing Caddy installation was found. Use the manual installation guide to keep its configuration.'
fi
command -v ss >/dev/null || die 'The installer needs the iproute2 package to check server ports.'
ports=$(ss -H -ltn '( sport = :80 or sport = :443 or sport = :8090 )')
[ -z "$ports" ] || die 'Ports 80, 443 and 8090 must be available for a fresh installation.'

umask 077
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
trap 'exit 1' HUP INT TERM
base="https://github.com/0xymg/pocketpress/releases/download/$release"
archive="pocketpress-$release-linux-$arch.tar.gz"
printf '%s\n' 'Downloading PocketPress…'
curl --fail --silent --show-error --location --retry 2 "$base/$archive" -o "$scratch/$archive"
curl --fail --silent --show-error --location --retry 2 "$base/SHA256SUMS" -o "$scratch/SHA256SUMS"
(
    cd "$scratch"
    awk -v name="./$archive" '$2 == name {print; found++} END {exit found != 1}' SHA256SUMS > checksum
    sha256sum --check checksum
    tar --extract --gzip --file "$archive" ./pocketpress
)

printf '%s\n' 'Setting up HTTPS and the PocketPress service…'
apt-get update
DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends caddy openssl
app_secret=$(openssl rand -hex 32)
encryption_key=$(openssl rand -hex 32)
setup_code=$(openssl rand -hex 32)

cat > "$scratch/environment" <<EOF
PP_ENV=production
PP_HTTP_ADDR=127.0.0.1:8090
PP_PUBLIC_URL=https://$domain
PP_TRUSTED_PROXIES=127.0.0.1/32
PP_DATA_DIR=/var/lib/pocketpress
PP_APP_SECRET=$app_secret
PP_ENCRYPTION_KEY=$encryption_key
PP_SETUP_TOKEN=$setup_code
EOF

cat > "$scratch/pocketpress.service" <<'EOF'
[Unit]
Description=PocketPress
After=network-online.target
Wants=network-online.target

[Service]
Type=exec
DynamicUser=yes
StateDirectory=pocketpress
StateDirectoryMode=0700
WorkingDirectory=/var/lib/pocketpress
EnvironmentFile=/etc/pocketpress/environment
ExecStart=/usr/local/bin/pocketpress serve
Restart=on-failure
PrivateTmp=yes
NoNewPrivileges=yes

[Install]
WantedBy=multi-user.target
EOF

cat > "$scratch/Caddyfile" <<EOF
$domain {
    reverse_proxy 127.0.0.1:8090
}
EOF

caddy validate --config "$scratch/Caddyfile" --adapter caddyfile
install -d -m 0700 /etc/pocketpress
install -m 0600 "$scratch/environment" /etc/pocketpress/environment
install -m 0755 "$scratch/pocketpress" /usr/local/bin/pocketpress
install -m 0644 "$scratch/pocketpress.service" /etc/systemd/system/pocketpress.service
systemctl daemon-reload
systemctl enable --now pocketpress.service
curl --fail --silent --show-error --retry 10 --retry-connrefused --retry-delay 1 --max-time 2 \
    http://127.0.0.1:8090/healthz >/dev/null || die 'PocketPress did not start. Check: journalctl -u pocketpress -n 50'
install -m 0644 "$scratch/Caddyfile" /etc/caddy/Caddyfile
systemctl enable caddy.service
systemctl restart caddy.service

printf '\nOpen https://%s/setup to finish installation.\nSetup code: %s\n' "$domain" "$setup_code"
