# Windows test checklist (before stable 0.10.0)

This is a hands-on checklist for your Windows 11 PC (Ryzen 5 5600H, 8 GB RAM). Automated tests
already pass, but these checks can only be done on a real Windows PC with real accounts.
Tick each box when the **Expected** result happens. If something is different, write down what
you saw and send it back (see section 14).

Use a **spare test project** and a **test domain or subdomain** for anything that publishes,
deletes or changes a server. Do not use a live customer website.

Before you start, note these facts (as of 10 Dec 2026):

- The newest test version is **v0.10.0-beta.6**. The newest stable version is **v0.9.2**.
- No published release is signed yet. Neither release has a `SHA256SUMS.txt.sig` file.
- The branch `fix/stable-0.10-readiness` builds the release public key into Rover, and its
  release job refuses to publish anything unsigned. So the first **signed** release will be the
  next one published after that branch is merged **and** the `UPDATE_SIGNING_KEY` secret is added
  on GitHub.

---

## 1. Before you start (backup)

- [ ] **1.1 Back up your Rover data.** Close Rover. Copy these folders to a USB drive or another
  folder:
  - `%APPDATA%\Rover` (settings and saved keys)
  - `%LOCALAPPDATA%\Rover` (app data and `rover.log`)
  - `Documents\Rover` (projects, backups, analytics)

  *Expected:* you have a copy of all three folders. Paste `%APPDATA%` into the File Explorer
  address bar to open it.
- [ ] **1.2 Note your current version.** Open Rover and look at **Settings**.

  *Expected:* it shows the installed version (for example 0.9.2 or a 0.10.0 beta).

## 2. SmartScreen and download warnings

- [ ] **2.1 Download** `Rover-Setup-0.10.0-beta.6.exe` from the
  [Releases page](https://github.com/aamitojj/rover/releases).

  *Expected:* Chrome or Edge may say "Dangerous download blocked". This happens because the
  installer is not code-signed and has no download reputation yet. Choose **Keep**, or
  **Keep anyway**.
- [ ] **2.2 Run the installer.**

  *Expected:* Windows may show "Windows protected your PC". Click **More info**, then
  **Run anyway**. Rover does not have a paid code-signing certificate, so this warning is normal.
  Update signing (section 5) is separate: it protects updates inside Rover.
- [ ] **2.3 Optional: check the download.** In PowerShell, in the download folder, run:
  `Get-FileHash .\Rover-Setup-0.10.0-beta.6.exe -Algorithm SHA256`
  Compare the result with the line for that file in `SHA256SUMS.txt` on the release.

  *Expected:* the two values are the same.

## 3. Clean install of the latest beta

- [ ] **3.1 Install** `Rover-Setup-0.10.0-beta.6.exe` on a PC or Windows user account that has
  never had Rover, if you have one. If not, use a fresh Windows user account.

  *Expected:* the installer finishes without errors and Rover opens in its own window.
- [ ] **3.2 Check the version** in **Settings**.

  *Expected:* it shows 0.10.0-beta.6.
- [ ] **3.3 Open each main page** from the sidebar: Dashboard, Projects, Integrations, Analytics,
  Monitoring, Hosting, Settings.

  *Expected:* every page opens, with no blank pages and no red error boxes.
- [ ] **3.4 Close Rover and open it again.**

  *Expected:* it opens normally and remembers the window size and position.

## 4. Upgrade from an installed 0.9.2

- [ ] **4.1 Start from 0.9.2.** If your PC has a newer beta, install `Rover-Setup-0.9.2.exe` over
  it first, or use a separate Windows user account with 0.9.2.
- [ ] **4.2 Before upgrading, write down** what you have in 0.9.2: number of projects, hosting
  servers, saved Integration Centre accounts, and Jiv settings.
- [ ] **4.3 Run** `Rover-Setup-0.10.0-beta.6.exe` and install over 0.9.2.

  *Expected:* it upgrades in place. It does not install a second copy.
- [ ] **4.4 Open Rover.**

  *Expected:*
  - The version is 0.10.0-beta.6.
  - All projects are still listed.
  - Hosting servers and Integration Centre accounts are still there.
  - Saved keys still work: open a server or integration and use its **Test** button.

## 5. Auto-update and signed updates

Rover builds from `fix/stable-0.10-readiness` onward carry the release public key. They install
an update only if the release has a valid `SHA256SUMS.txt.sig`.

- [ ] **5.1 Update channel.** In **Settings**, set the update channel to **Beta**.

  *Expected:* Rover can offer beta versions.
- [ ] **5.2 Unsigned update is refused.** Install a build that has the built-in key (the first
  release built from the readiness branch, or a build you make from it). Then click
  **Check for updates now** and try to install the newest release, if that release is unsigned.

  *Expected:* Rover refuses with *"this release is not signed (SHA256SUMS.txt.sig is missing).
  The update was NOT installed"*. Your installed version does not change.
- [ ] **5.3 Signed update works.** This needs **two signed releases**, for example beta.7 and
  beta.8. Install the older one, then click **Check for updates now**, then
  **Install and restart**.

  *Expected:* Rover downloads the update, says the checksum matches `SHA256SUMS.txt`, installs
  it and restarts on the newer version. Your projects and settings are still there.
- [ ] **5.4 Tampered update is refused.** This can only be tested safely with a test release that
  you control, not by changing a public release. If you have one, change one byte of a file in
  the release, or replace `SHA256SUMS.txt`.

  *Expected:* Rover refuses with a checksum or signature error ("checksum mismatch" or
  "the release signature is not valid"). Nothing is installed.
- [ ] **5.5 Old installs.** A 0.9.2 install has no built-in key. On the Beta channel it should
  still offer and install a newer signed beta.

  *Expected:* the update installs. Older versions check `SHA256SUMS.txt` only and ignore the
  signature file.

## 6. Integrations (one real account)

- [ ] **6.1 Open Integrations** (Integration Centre) and connect **Cloudflare** with a scoped API
  token (Zone: Read; DNS: Edit only if Rover should write records). Do not use the Global API key.

  *Expected:* the account is saved and its **Test** shows success and lists your zones.
- [ ] **6.2 Restart Rover.**

  *Expected:* the Cloudflare account is still connected and still tests OK. Keys are stored
  encrypted on this PC.

## 7. Nginx Direct on an Oracle Cloud Free VPS

Use a test project and a test domain or subdomain that points to the VPS.

- [ ] **7.1 Add the server.** Add your Oracle VPS as a hosting server with engine
  **Nginx Direct — recommended for static sites**.

  *Expected:* the connection test succeeds. If Rover asks you to trust the server's fingerprint,
  check it first.
- [ ] **7.2 Publish.** Create a test project, choose the Oracle server, and drop a small website
  folder or ZIP on the project's **Deploys** tab.

  *Expected:* the deploy job finishes without errors, and the site opens at the server's address.
- [ ] **7.3 HTTPS.** In **Project settings**, click **Set up / renew HTTPS**.

  *Expected:* Rover installs Certbot if needed, gets a certificate, and the site opens with
  `https://` and a padlock.
- [ ] **7.4 Deliberately failed publish.** Publish version A and note what the live page shows.
  Then start publishing version B, and while the job is uploading, turn off Wi-Fi for about
  30 seconds.

  *Expected:* the job ends with an error. The live site still shows version A. If the failure
  happened during the switch, the job log says
  *"Nginx switch failed; restoring previous release and configuration."* and then
  *"Previous release restored."*
- [ ] **7.5 Manual roll back.** In **Deploys**, use **Publish (roll back)** or **Roll back** on
  the older deploy.

  *Expected:* the live site shows the older version again.
- [ ] **7.6 Disable and enable.** In **Project settings**, click **Disable website**, then
  **Enable website**.

  *Expected:* while disabled, the site no longer shows your pages. After enabling, it shows them
  again. Saved website files are kept.
- [ ] **7.7 Logs.** Open the project's **Logs** tab.

  *Expected:* it shows visitor numbers and a **Raw log** from the server.
- [ ] **7.8 Delete.** In **Project settings → Danger zone**, click **Delete project** on the
  test project. Leave **Keep the files on the server** unticked.

  *Expected:* Rover asks you to type the project id. After deleting, the project is gone from
  the server. The copies on this PC stay.

## 8. Scheduled deploy

- [ ] **8.1** On a test project, save a draft deploy. In **Deploys → Scheduled publication**,
  choose that draft and a time a few minutes ahead.

  *Expected:* the schedule is shown as waiting.
- [ ] **8.2** Keep Rover open and the PC awake until the time.

  *Expected:* the draft is published once, at the set time.
- [ ] **8.3 Missed time.** Schedule another draft, then close Rover (and make sure no overnight
  task is keeping it running) until more than 15 minutes after the time. Then open Rover.

  *Expected:* the missed schedule is marked expired and is **not** published late.

## 9. Contact inbox (This PC hosting only)

- [ ] **9.1** On a project hosted on **This PC**, open **Analytics → This PC contact inbox** and
  click **Open contact inbox**. Turn on contact collection and confirm.

  *Expected:* collection is enabled. Rover reminds you to add a privacy notice.
- [ ] **9.2** Open the site in a browser and send the contact form.

  *Expected:* the message appears in the inbox. You can mark it read and delete it.
- [ ] **9.3** Check a project hosted on remote Nginx or Coolify.

  *Expected:* Rover says contact collection is supported only on This PC hosting.

## 10. Sitemap

- [ ] **10.1** In **Jiv Workbench**, choose a project and click **Generate sitemap**.

  *Expected:* Rover shows a sitemap you can review, and nothing is published without you.
- [ ] **10.2** Click **Submit published sitemap**. This needs a Search Console integration
  assigned to the project, with a credential that can write, and the sitemap must match the
  property and domain.

  *Expected:* Google accepts the sitemap, or Rover clearly says what is missing.

## 11. Jiv: drafts, Project Studio, Workbench, AI pool

- [ ] **11.1 Draft queue.** Open **Command Centre → Task centre → Draft queue**. Queue 2 or 3
  topics with **Queue drafts**.

  *Expected:* drafts are written and saved. Close and reopen Rover: the queue and saved drafts
  are still there.
- [ ] **11.2 Project Studio.** Open **Project Studio**. Try **Review a file change** and
  **Clone to staging** with a test project.

  *Expected:* changes are shown for review and saved as drafts. No live site changes.
- [ ] **11.3 Workbench.** In **Jiv Workbench → Project batch editing**, select up to 8 files,
  write an instruction and click **Generate batch**.

  *Expected:* you can review every replacement, then export a ZIP or save an unpublished draft.
  Nothing is deployed.
- [ ] **11.4 AI pool.** Open **Free AI pool** and check the providers listed.

  *Expected:* the page loads, shows provider status, and falls back to another provider if one
  fails.

## 12. Overnight mode

- [ ] **12.1 Turn it on.** In the draft queue, tick
  *"Keep Rover running in the background for this task after closing its window."* and queue
  several topics.

  *Expected:* the task shows **"Overnight enabled"**.
- [ ] **12.2 Close the window.** Close the Rover window while the task is queued.

  *Expected:* with overnight on, Rover keeps running in the background (check Task Manager for
  `rover.exe`). Without overnight, Rover exits.
- [ ] **12.3 Reopen Rover** from the Start menu.

  *Expected:* Rover comes to the front (it does not start a second copy) and shows the task and
  its progress.
- [ ] **12.4 Sleep and wake.** Put the PC to sleep for a few minutes, then wake it.

  *Expected:* after waking, Rover is still running. The task continues or shows a clear paused
  or error state. Nothing is lost or duplicated. Write down exactly what you see.
- [ ] **12.5 Quit Rover.** Use **Quit Rover** in the app.

  *Expected:* the Rover process stops.

## 13. Uninstall and reinstall

The installer says: *"Your projects (Documents\Rover) and settings (%APPDATA%\Rover) are kept on
uninstall."*

- [ ] **13.1 Uninstall** Rover from Windows **Settings → Apps → Installed apps**.

  *Expected:* the program is removed. `%APPDATA%\Rover` and `Documents\Rover` still exist.
- [ ] **13.2 Reinstall** the same beta.

  *Expected:* Rover opens with your projects, servers, integrations and settings as before.

## 14. Where logs are, and what to send back

| What | Where |
|---|---|
| Rover app log | `%LOCALAPPDATA%\Rover\rover.log` (older part in `rover.log.1`) |
| Update installer log | `%TEMP%\Rover-update.log` |
| Deploy and job logs | In Rover, the job panel shown while a job runs |
| Website visitor logs | Project → **Logs** tab → **Raw log** |

When something fails, send:
1. The checklist item number (for example 7.4).
2. A screenshot of the error.
3. `%LOCALAPPDATA%\Rover\rover.log`, and `%TEMP%\Rover-update.log` if it was an update.
4. The job log text, if a deploy or server job failed.
5. Your Rover version (Settings) and Windows version.

Before sending, check the logs for passwords, tokens or private keys and remove them.
