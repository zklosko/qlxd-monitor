# QLXD Monitor

A small utility for monitoring battery life on Shure QLX-D wireless microphones.

## Getting Started

Binaries can be found in the releases section. All versions create a config.json file in the binary's directory when first launched that needs to be edited with the receivers' IPs, NTFY notification handle, and battery warning level settings.

Example:

```json
{
  "receivers": [
    {
      "name": "Host Handheld",
      "host": "192.168.1.51",
      "ch": 1
    },
    {
      "name": "Panel Lav 1",
      "host": "192.168.1.52",
      "ch": 1
    },
    {
      "name": "Panel Lav 2",
      "host": "192.168.1.53",
      "ch": 1
    }
  ],
  "ntfyURL": "https://ntfy.sh/CHANGE-ME-to-something-unguessable",
  "thresholds": {
    "lowMin": 60,
    "critMin": 20,
    "lowBars": 1,
    "critBars": 0,
    "remindSec": 900
  }
}
```

After editing, close and reopen qlxd-monitor.

### Windows GUI

The "GUI" version lives in the system tray. It will create config.json, state.json, and qlxd.log files in the directory the utility runs from. These files are needed for the utility to operate.

### Windows and Linux Headless

There are headless builds for both Windows amd64, Linux amd64, and Linux arm64. All create config.json, state.json, and qlxd.log files in the directory the utility runs from. These files are needed for the utility to operate.

The headless builds include a REST API for checking status, manually triggering a battery check, and sending a test notification.

- GET / - Check status and current configuration
- POST /check - Manually trigger a battery check
- POST /test - Send a test notification

### Docker (amd64 only)

Pull and run the image with:

```bash
docker run -v ./some-dir:/qlxd --name qlxd-monitor ghcr.io/zklosko/qlxd-monitor:latest
```

The config file is generated at `/qlxd/config.json` and can be edited by attaching to the container and using vi (included in the image) or editing the mounted file; both require a container restart afterwards. The Docker image includes the REST API mentioned above.
