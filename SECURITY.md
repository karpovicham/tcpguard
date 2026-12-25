# Security model

Every caller must present a certificate trusted by the server, including callers of public methods. Use dedicated trust roots. The client verifies the hostname in its dial address. The demo CA and the public alex/password account are for local use only.

A certificate authenticates a peer. Application code decides which accounts it may use, how passwords are verified and which operations a user can perform. Register RequireAuth explicitly on protected methods. A login attempt clears any previous user on that connection. Logout, disconnect and expiry end access. There is no cross-connection session store or immediate account revocation mechanism.

Defaults are 100 simultaneous connections, 30 seconds for the handshake and 30 seconds per request including reading, handling and writing. Sessions last 30 minutes. Override MaxConnections, Timeout and SessionTTL on Server. Handlers share process privileges and must honor context deadlines.

Each server process allows five login attempts per leaf certificate per one-minute fixed window, including successful attempts. Up to 10,000 certificate entries are tracked. Clients sharing one certificate share a budget. A restart resets the counters. Deployments requiring account-based throttling or shared limits must implement those separately.

Keep private keys outside source control and build artifacts. Protect the development CA key. Plan certificate renewal and revocation before deployment. The library loads identities at startup and does not check revocation lists. Avoid logging credentials or payloads.

Report suspected issues privately to the maintainer through a confidential GitLab issue if available. Do not include live secrets.
