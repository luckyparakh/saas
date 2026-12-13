# Two planes, the public gateway, and admin access

Source: course slide "Two planes" ([planes.png](../planes.png)). Explanation is general
industry practice, not the author's implementation. How the course actually exposes
admin is covered (if at all) in a later episode.

## The slide

- **Application plane** (the product): monitor `:8082`, probers.
- **Control plane** (runs the business): identity `:8081`, billing `:8083`,
  entitlements `:8084`, metering `:8085`, notify `:8086`, audit `:8087`,
  analytics `:8088`.
- **Gateway** `:8080` is "the only public door".
- **Admin** `:8089` is "staff only" and not reached through the public gateway.

## 1. How the public reaches the other services

They don't, at least not directly. Only the gateway's port is open to the internet.
Every other service listens only on a private network:

| Where it runs | How the private network is set up |
| --- | --- |
| Docker Compose | Services share a Compose network. Only the gateway gets `ports: "8080:8080"`; the others have no `ports:` entry (or use `expose:`). |
| Kubernetes | Internal services use `ClusterIP` Services. Only the gateway sits behind an Ingress or LoadBalancer. |
| Cloud VMs / VPC | Internal services run in private subnets. Security groups allow traffic to them only from the gateway. |

```
customer ──internet──▶ gateway:8080 ──private network──▶ billing:8083
```

The gateway authenticates the caller and forwards the request to `billing:8083` by an
internal DNS name. Billing never sees the internet, only the gateway.

Second layer of protection: internal services often also check the token, or use mTLS
between services, so an attacker on the private network still can't call them freely.

Trap: in local development, all ports may be published to your machine so you can
`curl` each service. That's convenience, not how production is set up.

## 2. How staff reach admin

Admin gets its own door, and that door isn't on the public internet. Common options,
simplest first:

1. **VPN or private overlay network** (WireGuard, Tailscale, corporate VPN): admin's
   port is reachable only from inside the VPN.
2. **IP allowlist**: an internal load balancer accepts only office or VPN IP addresses.
3. **Bastion host or tunnel**: SSH tunnel or `kubectl port-forward` when needed.
4. **Identity-aware proxy** (Cloudflare Access, Google IAP, Pomerium): staff sign in
   with company SSO and MFA before the proxy lets them through.

Inside the admin service itself, usually also:

- A separate staff identity (SSO or a staff role), not the customer login.
- Role-based permissions (support vs. finance vs. superuser).
- An audit record for every action (likely one reason a separate audit service exists;
  my inference).

## 3. Why not put admin behind the public gateway?

My reading of the design, not the author's stated reasons:

- **Blast radius.** Admin can act across tenants (refunds, impersonation, quota
  overrides). With a separate door, a gateway bug or misrouted path can't expose it.
- **Different users, different authentication.** Gateway handles customer tokens; admin
  needs staff SSO and MFA. Keeping them apart avoids mixing two trust models.
- **Less exposure.** Not reachable from the internet means nobody outside can scan it,
  brute-force it or attack its login page.

## One line

The gateway is the front door for customers, admin is a locked staff entrance reachable
only through the VPN or SSO, and every other service has no outside door at all.
