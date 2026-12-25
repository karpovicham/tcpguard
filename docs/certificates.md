# Connect two agents to one collector

**On one machine?** Run `make collector` and `make agent` in separate terminals. They set up certificates automatically.

For a private test network, follow these three steps. Replace `10.0.0.100` with the collector’s private IP throughout. Run the commands from the TCPGuard repository root.

## What is mutual TLS 1.3?

[TLS 1.3](https://www.rfc-editor.org/rfc/rfc8446) encrypts the connection and detects changes to messages in transit. **Mutual** means both sides prove their identity before the first report.

```mermaid
sequenceDiagram
    participant A as Agent
    participant C as Collector
    C->>A: Server certificate
    Note over A: Verify the collector and its address
    A->>C: Client certificate
    Note over C: Verify the agent
    A->>C: Encrypted report
    C->>A: Encrypted reply
```

Each side proves it holds the matching private key without sending the key during the handshake. No user login is needed.

## 1. Create the certificates once

On a trusted machine with Make and OpenSSL, run

```sh
make monitoring-certs COLLECTOR=10.0.0.100
```

This creates three folders under `etc/monitoring/`. Each folder contains three files.

| File | Purpose |
| --- | --- |
| `server.pem` or `client.pem` | The certificate this host presents to the other side |
| `server.key` or `client.key` | This host’s private key. Keep it secret. |
| `ca.pem` | The shared public certificate of the certificate authority (CA) used to verify the other side |

## 2. Copy one folder to each host

Replace the SSH destinations with your own. Make sure `~/tcpguard-tls` does not already exist on the destination. Each copy creates it.

```sh
scp -r etc/monitoring/collector user@10.0.0.100:tcpguard-tls
scp -r etc/monitoring/agent-1   user@web-01:tcpguard-tls
scp -r etc/monitoring/agent-2   user@web-02:tcpguard-tls
```

Keep these folders private. Each agent needs only its own folder.

## 3. Start the programs

Use the collector’s address for `ADDR` on all three hosts. Set `CERT_DIR` to the local folder from step 2. This skips demo certificate generation. Each host needs Go 1.26 or newer and Make.

On the collector, allow TCP port 9993 from both agents and run

```sh
make collector ADDR=10.0.0.100:9993 CERT_DIR="$HOME/tcpguard-tls"
```

On each agent, run

```sh
make agent ADDR=10.0.0.100:9993 CERT_DIR="$HOME/tcpguard-tls"
```

**Check the connection.** Both agents should print `reply=ok`. The collector should show two different `peer=` values. If the certificate name fails verification, check that the agents dial the exact IP used in step 1.

The test certificates last 90 days. The script discards the CA key and won’t overwrite an existing set. To replace the set, move the old folders somewhere private and repeat all three steps for every host.

If private keys must stay on each host, generate them there and send only certificate signing requests (CSRs) to your CA.
