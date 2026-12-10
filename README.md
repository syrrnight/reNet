<p align="center">
  <img src="internal/icon/renet.png" alt="reNet app icon" width="144">
</p>

# reNet

reNet spreads new network connections across Wi-Fi, Ethernet, and phone hotspots. It runs on Windows, macOS, and Linux. It needs no account, VPN, or server.

Each connection stays on one adapter. Apps that open several connections can use several links at once; a single connection is still limited by one link.

## Download

Get the latest installers from the [reNet download page](https://syrrnight.github.io/reNet/) or [GitHub Releases](https://github.com/syrrnight/reNet/releases/latest).

- **Windows:** x64 installer (`renet-setup.exe`)
- **Linux:** one bundle for x86_64 and ARM64 (`renet-linux-universal.tar.gz`); extract it and run `sudo ./install.sh`
- **macOS Intel:** `renet-macos-intel.pkg`
- **macOS Apple silicon:** `renet-macos-apple-silicon.pkg`

The tray checks GitHub Releases at startup and every six hours. When an update is available, click its version in the tray menu to download, verify, and install it there. It does not open a browser. Linux asks the system for administrator approval; Windows and macOS use their installers.

## Install from a terminal

On Windows, run this in PowerShell:

```powershell
irm https://raw.githubusercontent.com/syrrnight/reNet/main/install.ps1 | iex
```

On Linux or macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/syrrnight/reNet/main/install.sh | sh
```

Start the tray with `renet tray`. On Linux, the installer grants the network capabilities the tray needs. On macOS, the installer also configures the passwordless tray launch; it asks for your password once.

## What it does

reNet creates a virtual network adapter. It accepts app traffic there, then opens each new connection through one of the physical adapters. The scheduler shares new connections according to link health, measured throughput, and current load. Existing connections stay on their original adapter.

Use it for workloads that open multiple connections, such as browser sessions, downloads, and cloud uploads. A speed test or one long-lived connection will use one link at a time.

## ISP names and privacy

**Show ISP Names** is on by default. For each adapter, reNet asks `ipwho.is` which provider serves its public IP; it uses `ipinfo.io` if that lookup fails. Each service can see the adapter's public IP. Turn off **Show ISP Names** in the tray menu to stop these lookups.

reNet has no accounts, analytics, or telemetry. It also:

- checks `api.github.com` for release metadata and downloads updates from the reNet GitHub repository;
- makes small connection checks to Cloudflare (`1.1.1.1`) and Google (`8.8.8.8`) over port 443 to test whether each adapter has internet access.

These checks do not send your app traffic to a reNet server. reNet is not a VPN and does not encrypt traffic.

## Help and development

Report bugs at [GitHub Issues](https://github.com/syrrnight/reNet/issues). For security reports, see [SECURITY.md](SECURITY.md). Technical notes and build instructions are in [docs/DEVELOPING.md](docs/DEVELOPING.md). Changes are listed in [CHANGELOG.md](CHANGELOG.md).

Maintained by **night**. Licensed under MIT; see [LICENSE](LICENSE) and [third-party notices](THIRD-PARTY-NOTICES.md).

Inspired by Net Merge.
