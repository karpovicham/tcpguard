# Security

The demo uses a local certificate authority and a public account (`alex` / `password`). Keep both for local testing. TCPGuard has not had an independent security audit.

## Who can connect?

Every client needs a certificate signed by a CA the server trusts, even for `ping`. The client checks the server’s certificate and hostname. Use dedicated trust roots and protect private keys. TCPGuard loads certificates when the server starts or a client dials. It does not check revocation lists.

## Who can run a command?

You decide. Add `tcpguard.RequireAuth` to methods that need a user. Your credential verifier receives the peer certificate so it can check whether that device may use the account. Your handler must still check permission for the requested resource.

A login attempt that reaches authentication clears the previous session, even if the new credentials fail. Logout, expiry and disconnect also end the session. There is no central session store for revoking access across connections.

[Message limits](docs/configuration.md#server-settings) apply per certificate on one server. Clients sharing a certificate share a limit. A restart resets the counters. Add account-level throttling in your application if you need it.

## What can a client see?

A handler can return a public `tcpguard.Code`. Use fixed values without sensitive details. Ordinary handler errors return `INTERNAL`. A panic in a synchronous handler or verifier clears the session and returns `INTERNAL`. Your application is responsible for goroutines it starts.

TCPGuard’s optional logs omit payloads, credentials, panic values and application error text. Apply the same care to your own logs.

## Report a problem

Use [GitHub private vulnerability reporting](https://github.com/karpovicham/tcpguard/security/advisories/new) if enabled. Otherwise, open an issue asking for a private contact without disclosing the vulnerability. Include the affected version, what happened and how to reproduce it using test data. Keep live credentials and private keys out of the report.
