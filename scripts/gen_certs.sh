#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
mkdir -p etc
umask 077

if [ "${FORCE:-0}" != 1 ] && [ -f etc/ca.pem ] && [ -f etc/ca.key ] && \
	[ -f etc/server.pem ] && [ -f etc/server.key ] && \
	[ -f etc/client.pem ] && [ -f etc/client.key ]; then
	printf 'Certificates already exist (set FORCE=1 to regenerate).\n'
	exit 0
fi

log_file=$(mktemp etc/.gen-certs.XXXXXX)
trap 'rm -f "$log_file"' EXIT

run_openssl() {
	if ! openssl "$@" >"$log_file" 2>&1; then
		cat "$log_file" >&2
		return 1
	fi
}

run_openssl req -x509 -newkey rsa:3072 -nodes -days 3650 -sha256 \
	-keyout etc/ca.key -out etc/ca.pem \
	-subj "/CN=tcpguard-demo-ca"

run_openssl req -new -newkey rsa:3072 -nodes -sha256 \
	-keyout etc/server.key -out etc/server.csr \
	-subj "/CN=server"
cat > etc/server.ext <<'EOF'
basicConstraints=CA:FALSE
keyUsage=digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
subjectAltName=DNS:server,DNS:localhost,IP:127.0.0.1
EOF
run_openssl x509 -req -in etc/server.csr -CA etc/ca.pem -CAkey etc/ca.key \
	-CAcreateserial -days 825 -sha256 -extfile etc/server.ext \
	-out etc/server.pem

run_openssl req -new -newkey rsa:3072 -nodes -sha256 \
	-keyout etc/client.key -out etc/client.csr \
	-subj "/CN=tcpguard-demo-client"
cat > etc/client.ext <<'EOF'
basicConstraints=CA:FALSE
keyUsage=digitalSignature,keyEncipherment
extendedKeyUsage=clientAuth
EOF
run_openssl x509 -req -in etc/client.csr -CA etc/ca.pem -CAkey etc/ca.key \
	-CAcreateserial -days 825 -sha256 -extfile etc/client.ext \
	-out etc/client.pem

chmod 600 etc/ca.key etc/server.key etc/client.key
rm -f etc/server.csr etc/client.csr etc/server.ext etc/client.ext etc/ca.srl
printf 'Generated development CA and server/client certificates.\n'
