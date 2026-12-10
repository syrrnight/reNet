# Security

## Reporting a problem

Please **do not open a public issue** for a security problem.

Report it privately using **Report a vulnerability** on the repository's
[Security tab](https://github.com/syrrnight/renet/security/advisories/new).

Please include what you found, the steps to reproduce it, and your OS and `renet version`. The
maintainer, night, will respond as soon as possible and credit you in the fix if you want.

## Supported versions

Only the [latest release](https://github.com/syrrnight/renet/releases/latest) gets fixes.

## What matters most

renet runs with administrator or root rights, so these are the parts to look at:

- **macOS:** `sudo renet install` copies the binary to `/usr/local/bin` and adds
  `/etc/sudoers.d/renet`, which lets your user run exactly `renet tray` and `renet cleanup` as
  root without a password. Its state lives in the root-owned `/var/run/renet`. Ways to turn that into
  more than it should allow are in scope.
- **Linux:** the binary is given `CAP_NET_ADMIN` and `CAP_NET_RAW` with `setcap`.
- **Windows:** the installer and the elevated tray.
- Anything that lets a normal user run code as root or admin, read or write files through the root
  process, or leave the machine without a working network after a crash.

renet is not a VPN. Your traffic goes straight out of each adapter and is not encrypted by renet.
That is by design and not a vulnerability.
