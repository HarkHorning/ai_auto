# TLS Certificate Expiry Warning

## Symptoms
- Event code: `TLS_EXPIRY_SOON`
- Handshake failures or certificate-not-after alerts on ingress gateways

## First Checks
- Verify leaf and intermediate expiration dates on the affected listener.
- Confirm automated renewal job status and ACME/PKI agent logs.
- Check if a manual rotation change ticket is already scheduled in the current window.
