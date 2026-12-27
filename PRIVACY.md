# Rover Privacy Policy

**Effective date:** 27 December 2026

This policy explains what Rover does with data. Rover is a Windows desktop app that publishes websites to servers you control. It was checked against the Rover source code in this repository.

## Summary

- Rover runs on your PC. It has no Rover account and no server run by the developer.
- Rover does not send usage data, crash reports, analytics or telemetry to the developer.
- Secrets you save in Rover (API tokens, keys, passwords for connected services) are encrypted with Windows DPAPI and stored on your PC.
- Rover contacts third-party services only when you connect them, use a feature that needs them, or when it checks for updates on GitHub.
- If you turn on Rover Analytics for a website, visitor data is stored on your PC, not sent to the developer.

## Who is responsible

The developer of Rover is the maintainer of the GitHub repository [aamitojj/rover](https://github.com/aamitojj/rover). Because Rover does not send your data to the developer, the developer does not hold personal data about you or your website visitors.

For websites you publish with Rover, **you** decide what those sites collect (for example through Rover Analytics or contact forms). You are responsible for telling your visitors about it and for following the privacy laws that apply to you.

## Data stored on your PC

Rover keeps its data in these folders:

| Folder | Contents |
| --- | --- |
| `%APPDATA%\Rover` | Settings (`config.json`), encrypted secrets, Rover's own SSH key, Rover Analytics data, contact form messages, Jiv chat history and task history |
| `%LOCALAPPDATA%\Rover` | The optional offline AI ("brain"), window data and `rover.log` |
| `Documents\Rover` | Your project files, deploy history and local backups |

Older versions used `%APPDATA%\Dilreet`, `%LOCALAPPDATA%\Dilreet`, `Documents\Dilreet` or `%APPDATA%\HostPanel`. Rover moves these on first start when it can. If a move fails, it keeps using the old folder.

### Secrets

- API keys and tokens for connected services, OAuth tokens, Rover's own SSH key and the analytics privacy salt are encrypted with **Windows DPAPI**. DPAPI ties the encryption to your Windows user account, so another user on the same PC cannot decrypt them. On Linux and macOS development builds, they are stored in a file only your user can read instead.
- SSH login passwords and key passphrases are kept in memory only while Rover runs. They are not saved to disk.
- Secrets are never sent to the developer.

## Third-party services Rover contacts

Rover talks to a third-party service only when you set it up or use a feature that needs it. What is sent depends on the action, and usually includes the credentials you saved for that service and the details of the request (for example a domain name, a project name or files to deploy). Each service handles data under its own privacy policy.

| Service | When | What is involved |
| --- | --- | --- |
| Your server (VPS or home server) over SSH | When you connect, deploy or manage sites | SSH login, commands, site files, logs |
| Coolify (on your server) | When you use the Coolify engine | API requests with your Coolify token. When you check for a Coolify update, Rover reads the public version list at `cdn.coollabs.io` |
| GitHub, GitLab, Bitbucket, Azure DevOps, Netlify, Vercel | When you import a project or turn on auto-deploy from Git | Repository downloads and API requests, with your token if you added one |
| Cloudflare | When you use Cloudflare DNS, tunnels or "fully automatic" domains | API requests with your Cloudflare token. Tunnels download `cloudflared` from GitHub releases |
| DigitalOcean | When you sign in or use DigitalOcean | OAuth sign-in or API token, server and DNS requests |
| Other cloud hosts (for example Hetzner, Vultr, Linode, AWS, Google Cloud, Azure, Oracle, Scaleway, UpCloud, Contabo, Hostinger) | When you connect them in the Integration Centre | API requests with the credentials you saved |
| GoDaddy, Porkbun and other registrars | When you manage DNS | API requests with your registrar keys, or links that open the registrar's website |
| Supabase, Firebase | When you turn on optional metadata sync | Project names, domains, deploy information and a few settings. SSH private keys, tokens and other secrets are not synced |
| S3-compatible storage, Supabase Storage | When you choose a cloud backup destination | Backup ZIP files. Backups do not include secrets |
| Google Analytics (GA4), Search Console, AdSense | When you connect them to see reports | Read-only report requests (see Google section below) |
| AI providers | When you add an AI provider and accept its one-time consent | Your chat messages and, unless you switch it off, a summary of your app status (see AI section below) |
| Wikipedia, Europe PMC | When you use Jiv's research features | The search terms of the research request |
| GitHub releases (`api.github.com`, `github.com`) | Update checks and update downloads | See "Update checks" below |
| Hugging Face, GitHub (llama.cpp), Ollama | When you choose to download the offline AI or a local AI tool | The download request |
| Email (SMTP) server or webhook URL you configure | When you turn on alerts | Alert messages about your sites |

Rover also looks up DNS records and checks whether your websites respond. These checks go to public DNS servers and to your own sites.

### Update checks

By default, Rover checks GitHub Releases for a new version about 45 seconds after it starts and then about once a day. You can also check by hand. The request goes to GitHub's public API and includes the usual connection details, such as your IP address and a `Rover/<version>` user agent. It does not include your settings, projects or secrets. You can turn automatic checks off in Settings → Updates, or set `ROVER_NO_UPDATE_CHECK=1`.

### AI providers

Jiv, the helper in Rover, uses AI on your PC by default. A cloud AI provider is used only after you add its key and accept a one-time consent for that provider. Supported providers include OpenAI, Anthropic, Google Gemini, xAI, OpenRouter, Mistral, Groq and DeepSeek. You can also enter a **custom OpenAI-compatible endpoint**, including a server you run yourself. In that case your messages go to the address you entered.

For cloud providers, Rover removes secrets from your messages and from the app status before sending, and removes IP addresses from the app status. You can switch off attaching the app status to cloud requests.

### Google user data

If you use Google features, Rover may access Google data in these ways:

- **Sign in with Google** (OAuth, loopback with PKCE, using an OAuth client ID you create). The default scopes are `openid`, `email` and `profile`, which give Rover your basic profile (such as your email address and name). Access and refresh tokens are stored encrypted on your PC.
- **Google Analytics (GA4):** `https://www.googleapis.com/auth/analytics.readonly`
- **Google Search Console:** `https://www.googleapis.com/auth/webmasters.readonly` for reports. Submitting a sitemap uses `https://www.googleapis.com/auth/webmasters`, which allows changes.
- **Google AdSense:** `https://www.googleapis.com/auth/adsense.readonly`
- You can also connect a Google **service account** JSON for these reports or for Google Cloud and Firebase hosting. A service account can use the scopes `cloud-platform`, `cloud-platform.read-only`, `firebase`, `datastore`, `firebase.database`, `identitytoolkit` and `devstorage.read_only`, depending on the feature.

Google data is requested directly from Google by Rover on your PC and shown to you in Rover. It is not sent to the developer. You can disconnect Google in Rover, and you can remove Rover's access at [Google Account permissions](https://myaccount.google.com/permissions).

**Limited Use statement:** Rover's use and transfer to any other app of information received from Google APIs will adhere to the [Google API Services User Data Policy](https://developers.google.com/terms/api-services-user-data-policy), including the Limited Use requirements.

## Rover Analytics and contact forms (your website visitors)

Rover Analytics is optional and first-party. It uses no cookies.

- A small script on the site sends a request to `/__rover/e` with the page path, the referring page (without its query string), the screen size and the page load time.
- Rover can also read the site's nginx access log.
- Rover stores for each visit: the date, the project, the page path, the referrer, device and browser type, country (and region/city if available), page load time, and whether the visit looks like a bot.
- The visitor's IP address is **not stored**. It is used only to make a daily code (a salted hash of the IP address and browser) to estimate unique visitors, and to look up a country. The country comes from Cloudflare's `CF-IPCountry` header or from a geolocation database you provide.
- For sites hosted on this PC, the data is saved in `%APPDATA%\Rover\analytics`.
- The analytics settings include a retention period (90 days by default).

If you enable contact forms, messages visitors send (name, email, subject and message) are saved in `%APPDATA%\Rover\contact-inbox`.

None of this data is sent to the developer.

## Crash reports

If Rover crashes, it saves a crash report on your PC in `%APPDATA%\Rover\crashes`. A report contains the Rover version, the operating system and architecture, the time, where the crash happened, the error and the technical stack trace. Secrets and IP addresses are removed from the report. Rover keeps the last 10 reports.

**Nothing is sent automatically.** The next time Rover starts, it shows a small notice if there is a new crash report. You can choose **Report on GitHub**, which opens a new GitHub issue with the report filled in, in your browser. You can review and edit it before you submit it, and it is only sent if you submit it. GitHub issues are public. Or choose **Dismiss**. Dismissed reports stay in the `crashes` folder until they are replaced by newer ones, and you can delete that folder at any time.

## Telemetry

Rover has no telemetry, crash reporting or usage tracking that reports to the developer. The only automatic network request Rover makes on its own is the update check to GitHub described above.

## Retention and deletion

- Data stays on your PC until you delete it or remove Rover's folders.
- Uninstalling Rover removes the program, but **keeps** your settings (`%APPDATA%\Rover`) and projects (`Documents\Rover`). This is intentional, so reinstalling does not lose your work.
- To delete everything, uninstall Rover and then delete:
  - `%APPDATA%\Rover` (and `%APPDATA%\Dilreet` or `%APPDATA%\HostPanel` if they still exist)
  - `%LOCALAPPDATA%\Rover` (and `%LOCALAPPDATA%\Dilreet` if it still exists)
  - `Documents\Rover` (and `Documents\Dilreet` if it still exists), if you no longer need your project files
- Disconnecting a service in Rover removes its saved credentials from Rover. To revoke access fully, also delete the token or app permission at that service.
- Data stored on your servers or with third-party services (for example backups in S3 or synced metadata in Supabase) must be deleted there.

## Children

Rover is a tool for building and hosting websites and is not directed at children. The developer does not knowingly collect personal data from children.

## Your rights (GDPR, India DPDP Act and other laws)

Depending on where you live, you may have rights to access, correct, delete or export your personal data, to withdraw consent, and to complain to a data protection authority. Because the developer does not receive or store your data, you can exercise these rights yourself by deleting or editing the data on your PC as described above. If you have questions, contact us as described below.

If you run a website with Rover Analytics or contact forms, you are responsible for handling requests from your visitors about their data.

## Changes

If this policy changes, the new version will be published in this repository with a new effective date.

## Contact

- GitHub issues: [https://github.com/aamitojj/rover/issues](https://github.com/aamitojj/rover/issues)
- Email: [contact email]

Please do not post passwords, tokens or private keys in a public issue.
