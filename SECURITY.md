# Security

The frame sits on a home network for years with nobody looking after it, so it is locked down by default and keeps its data at home.

## What it protects against

Other people and devices on your network, anything on the internet, and tampered downloads or updates. It does not protect against someone with physical access to the device.

## How

- **Only reachable at home.** The settings work only from your home network and Tailscale; a firewall blocks the rest. Home-network access can be switched off.
- **Nobody else can claim it.** Until a password is set, setup needs a one-time code shown on the screen.
- **One strong password.** Stored as an argon2id hash, with lockouts after wrong tries and protection against cross-site requests.
- **Least privilege.** On the Pi, the app runs as its own user in a systemd sandbox and never runs anything as root. SSH is key-only and can be switched off.
- **Trusted updates.** Every release is signed with two different keys, kept off the repo. The Pi installs an update only if both signatures match, and never goes back to an older version.
- **Future-proof encryption.** Release signatures, HTTPS (`-https`) and SSH use algorithms designed to hold up against future quantum computers.

## Limits

- The screen itself is trusted without a password. On a shared PC, any local user can change the settings.
- Plain HTTP on the home network isn't encrypted; use `-https` or Tailscale.
- Tailscale's own encryption is not yet quantum-resistant.

## Reporting a problem

Please open a [private security advisory](https://github.com/Pheadar/yet-another-pi-frame/security/advisories/new) rather than a public issue.
