# Rover FAQ

Answers to common questions about installing, updating and using Rover. If your question is not here, see [SUPPORT.md](../SUPPORT.md).

## Installing

### Windows says "Windows protected your PC" (SmartScreen)

Rover is not code-signed yet, so Windows SmartScreen may warn you. If you downloaded Rover from the official [GitHub Releases](https://github.com/aamitojj/rover/releases), click **More info**, then **Run anyway**.

### Installer or portable?

- **Installer** (`Rover-Setup-<version>.exe`) installs Rover for your Windows user and adds a Start-menu entry.
- **Portable** (`rover.exe`) runs from any folder you can write to.

### Rover says WebView2 is missing

Rover's window uses Microsoft Edge WebView2, which is included in Windows 11 and most Windows 10 PCs. If it is missing, Rover offers to open the [Microsoft WebView2 download page](https://developer.microsoft.com/microsoft-edge/webview2/) or to use your browser instead. Install the WebView2 Runtime and start Rover again.

## Updating

### How do I update?

Rover checks GitHub Releases for new versions by default. When an update is available, a badge appears in the app. You can also use **Settings → Updates → Check for updates**. Rover verifies each update's SHA-256 checksum, and signed releases are also checked with an ed25519 signature.

### How do I turn off update checks?

Turn off **Check automatically** in Settings → Updates, or set the environment variable `ROVER_NO_UPDATE_CHECK=1`.

### Do updates remove my settings or projects?

No. Updates keep your settings and projects.

## Where Rover keeps its data

| Folder | Contents |
| --- | --- |
| `%APPDATA%\Rover` | Settings (`config.json`), encrypted secrets, Rover Analytics data, contact form messages, Jiv history |
| `%LOCALAPPDATA%\Rover` | Offline AI files, window data, `rover.log` |
| `Documents\Rover` | Project files, deploy history, local backups |

To open a folder, paste its path into the File Explorer address bar.

Older versions used folders named `Dilreet` or `HostPanel`. Rover moves them on first start when it can.

## How do I reset Rover?

1. Close Rover.
2. To reset settings only, rename or delete `%APPDATA%\Rover`. Rover creates new settings on the next start. This removes saved servers, tokens and keys from Rover.
3. To start completely fresh, also remove `%LOCALAPPDATA%\Rover`. Your project files in `Documents\Rover` are separate; keep them if you still need them.

Make a copy of the folders before deleting them if you might need them later.

## How do I uninstall Rover?

Uninstall Rover from **Settings → Apps → Installed apps** in Windows, or delete `rover.exe` if you use the portable copy. Uninstalling keeps your settings and projects. To remove them too, delete the folders listed above.

## SSH and connection problems

### Rover asks for my server password every time

SSH passwords are kept in memory only and are not saved. When you connect with a password, keep **Remember this server** ticked, or click **Remember this server for next time**. Rover then installs its own SSH key on the server, so it can reconnect without the password.

### "SERVER HOST KEY CHANGED"

The server's identity is different from the one Rover saved. This happens after a server is reinstalled or rebuilt. If you did that, click **Forget host key** in Setup and connect again. If you did not, stop and check the server, because someone may be intercepting the connection.

### Rover cannot connect

- Check that the server is running and reachable, and that port 22 is open.
- Check the IP address, SSH user and port in Settings.
- If you use your own SSH key, check the key file still exists. PuTTY `.ppk` keys must be converted with PuTTYgen.
- If the SSH user is not `root`, the user needs `sudo` rights.

### Rover says it is reconnecting

Rover reconnects by itself when the connection drops, if its SSH key is installed on the server. If it cannot reconnect, connect again from the app.

## Crash reports

If Rover crashes, it saves a crash report in `%APPDATA%\Rover\crashes` (the last 10 are kept). Nothing is sent automatically. On the next start, Rover shows a notice with **Report on GitHub**, which opens a new issue with the redacted report filled in for you to review and submit, and **Dismiss**. Please check the report for anything private before you submit it, because GitHub issues are public.

## Privacy and security

- [Privacy policy](../PRIVACY.md)
- [Terms of use](../TERMS.md)
- [Security policy](../SECURITY.md)
