# Yet Another Pi Frame

Raspberry Pi photo frame: Go single binary (web UI embedded) + WPE WebKit (cog) kiosk under cage, Pi OS Lite 64-bit. Keep it light.

- User-facing text in English, pt-PT and Romanian: every string goes through `web/i18n.js` (`tr()`, `data-t`); server errors are short codes translated by `errText()`.
- Web files are embedded: rebuild after editing `web/`.
- Access: LAN (switchable) + Tailscale only; mutating requests need the session cookie and `X-Frame: 1`.
- Releases are signed (`deploy/release.sh`); frames verify against `deploy/release-signers`. The signing key never enters the repo.
- Versions are semver tags (`v1.2.0`). Releases carry Ed25519 (`.sig`) and ML-DSA (`.mldsa`) signatures; both must verify.
- It also runs off the Pi (Windows, macOS, Linux, Docker): Pi-only features must degrade quietly when their tools are missing.
