#!/bin/sh
# One-shot test identities. Only the public CA certificate goes into each folder.
set -eu
umask 077

host=${COLLECTOR:-}
case "$host" in
    ''|*[!a-zA-Z0-9.-]*|-*|.*)
        echo 'Usage: make monitoring-certs COLLECTOR=10.0.0.100 (IPv4 or DNS name, no port)' >&2
        exit 1 ;;
esac
case "$host" in
    *[!0-9.]*) san="DNS:$host" ;;
    *) san="IP:$host" ;;
esac

out=etc/monitoring
if [ -e "$out" ]; then
    echo "$out already exists. Move it to a private location before generating a new set." >&2
    exit 1
fi

mkdir -p etc
tmp=$(mktemp -d etc/.monitoring.XXXXXXXX)
cleanup() {
    status=$?
    if [ "$status" -ne 0 ] && [ -f "$tmp/openssl.log" ]; then
        tail -n 5 "$tmp/openssl.log" >&2
    fi
    rm -rf "$tmp"
}
trap cleanup EXIT
mkdir "$tmp/hosts"

cat > "$tmp/ca.cnf" <<'CONF'
[req]
distinguished_name = dn
prompt = no
x509_extensions = ca
[dn]
CN = TCPGuard monitoring test CA
[ca]
basicConstraints = critical,CA:TRUE,pathlen:0
keyUsage = critical,keyCertSign,cRLSign
subjectKeyIdentifier = hash
CONF

openssl req -new -x509 -newkey rsa:3072 -nodes -sha256 -days 90 \
    -config "$tmp/ca.cnf" -keyout "$tmp/ca.key" -out "$tmp/ca.pem" 2>"$tmp/openssl.log"

issue() {
    dir="$tmp/hosts/$1"
    role=$2
    mkdir "$dir"
    cp "$tmp/ca.pem" "$dir/ca.pem"
    printf 'basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=%sAuth\n' "$role" > "$tmp/extensions"
    if [ "$role" = server ]; then
        printf 'subjectAltName=%s\n' "$san" >> "$tmp/extensions"
    fi

    openssl req -new -newkey rsa:2048 -nodes -sha256 -subj "/CN=$1" \
        -keyout "$dir/$role.key" -out "$tmp/request.csr"
    openssl x509 -req -in "$tmp/request.csr" -CA "$tmp/ca.pem" -CAkey "$tmp/ca.key" \
        -CAcreateserial -days 90 -sha256 -extfile "$tmp/extensions" -out "$dir/$role.pem"
    openssl verify -CAfile "$dir/ca.pem" -purpose "ssl$role" "$dir/$role.pem"
}

{
    issue collector server
    issue agent-1 client
    issue agent-2 client
} 2>"$tmp/openssl.log"

mv "$tmp/hosts" "$out"
echo "Created $out/{collector,agent-1,agent-2} for $host. See docs/certificates.md."
