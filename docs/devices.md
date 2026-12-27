# Sync and back up multiple computers

[User guide](guide.md) · [简体中文](devices.zh-CN.md)

On 0.0.25, open **Project handoff → Devices**. On 0.0.26 and later, choose **Devices** at the bottom of the sidebar on each computer. It opens **Device group**. Switch to **Local network** for a direct transfer or **Sync &amp; backup** for continuous sync. An empty archive can receive data. Cross-device features are off by default. MemoDock operates no hub, relay or backup service.

![Devices in the sidebar with Device group, Local network and Sync & backup](images/devices-en.png)

| Goal | Setup |
| --- | --- |
| Work on several computers and add a new one later | Choose **Sync &amp; backup**, the same destination and recovery code, and two-way sync on each computer. |
| Back up to your own storage | Use backup only on the source and pull only on the destination. |
| Connect computers on different networks | Host your own device group. Invite each member, then enable full sync separately. |
| Share a few chats or project memories | Choose **Local network → Send** or **Device group → Send to devices**. Preview and merge on the receiving computer. |

## Continuous sync

1. Make a separate [local backup](guide.md#backup-and-restore). On your first computer, open **Devices → Sync &amp; backup** and choose a dedicated location below. Keep the live database, its data folder and parent folders outside your cloud sync folder.
2. Generate a recovery code and save it separately in a password manager. For an existing backup, use its original code. Confirm you saved it, choose a direction and start sync. Check the result and let your drive client finish uploading.
3. Point the other computers at the same destination and enter the same recovery code. You can start with pull only. Check an old chat, an attachment and a decision. To change direction, stop sync and configure it again with the same code.
4. Leave the app running. Sync runs at startup, after setup and every five minutes. Each computer writes its own index so they can work concurrently. Two-way sync pulls other devices’ changes before uploading changed chats. After an outage, the next round catches up. You can check progress, view the last successful sync and cancel one run without undoing imports or stopping future runs. For an immediate check, choose **Sync now** on the sender, then on the receiver.

| Destination | What to enter |
| --- | --- |
| Device hub | Join your own group and turn on backup hosting on the hub. Use the same recovery code on each computer. Encrypted files live on your hub. |
| Synced folder | Choose a dedicated, writable folder from [OneDrive](https://support.microsoft.com/en-us/onedrive/sync-your-computer-s-files-and-folders-with-onedrive), [iCloud Drive](https://support.apple.com/guide/icloud-windows/icw0144825a5/icloud), [Google Drive](https://support.google.com/drive/answer/13470231), [Dropbox](https://help.dropbox.com/sync/check-sync-status) or a similar desktop client. Keep the files downloaded. Local paths can differ. Your drive client handles cloud delivery. |
| WebDAV | Use an existing HTTPS folder, username and app password. Examples include [Nextcloud](https://docs.nextcloud.com/server/latest/user_manual/en/files/access_webdav.html), [Synology](https://kb.synology.com/en-us/DSM/help/WebDAVServer/webdav_server) and [Jianguoyun](https://help.jianguoyun.com/?p=2622). Allow listing, reading and writing. Provider limits on file counts, requests and bandwidth still apply. |
| Encrypted link | Pull only. Your HTTPS endpoint can return one ZIP containing the backup folder’s `.index` and `.mdv` files. Alternatively return a single device’s index and serve its blocks under their original names in the same directory. |

For other drive clients, test a file in each direction before using two-way sync. Upload-only folders are suitable for backups. The app does not sign in to individual providers. Share pages, redirects, URLs with embedded credentials or query signatures and ordinary conversation ZIPs do not work as encrypted links. For [S3](https://docs.aws.amazon.com/AmazonS3/latest/userguide/download-objects.html), [OSS](https://help.aliyun.com/zh/oss/user-guide/download-files/) or [COS](https://cloud.tencent.com/document/product/436/7753), you can expose the HTTPS read endpoint within your private network. Keep the bucket private.

**Protect the recovery code.** Invitations authorize one join or transfer. The recovery code decrypts the entire backup. Send it separately and keep a safe copy. MemoDock cannot recover it. Restrict local account access to `device-sync.json` (recovery code and WebDAV credentials) and `device-group.json` (device identity) in your data directory. Never sync these files. Stopping sync removes local sync settings and keeps your archive and remote data.

## Host a device group

1. On a trusted computer that stays on, choose **Device group → Start hub**. Pick a name and a listening address such as `192.168.1.20:43150`. Other computers on that network can use the same address. Binding to `0.0.0.0` covers all IPv4 interfaces. Prefer a private network or VPN interface.
2. For other networks, provide a reachable VPN address, hostname or TCP port mapping. For example, forward `home.example.com:443` to `192.168.1.20:43150` and advertise the former. Use brackets around IPv6 addresses. Keep the hub’s original certificate intact. Restrict firewall access to trusted sources. Never forward the local extension or MCP ports.
3. Create a private invitation for each member. On each computer choose **Join group**, give it a distinct name and paste its invitation. Each is single-use and expires in five minutes. Leaving the management page or making a new invitation revokes the previous unused one. Groups support up to 64 devices including the hub.
4. Refresh the member list to check who is online or revoke a member. Devices check in every 20 seconds and appear offline after 45 seconds without a heartbeat. Closing the hub app stops the service. Restarting keeps registration and encrypted backups and clears temporary deliveries. Back up to another location before replacing the hub.

**Backup hosting is off by default.** Enable hosting on the hub to store encrypted backups. You can view usage and set a 1, 8, 32 or 128 GiB limit. The default is 8 GiB. Stopping hosting prevents access to backed up files while preserving them. Registration and temporary transfers still work.

Your hub sees member names, presence, delivery metadata and file sizes. Connections use TLS with a certificate fingerprint in the invitation. **Your hub can read temporary shares** and holds them in memory for up to five minutes. **Full backups are encrypted on the client** and require the recovery code. Revocation blocks subsequent access. It cannot erase downloaded data or a known recovery code. If you lose a computer, revoke drive access and use a new location and recovery code.

## Share selected chats

Under **Local network → Send** or **Device group → Send to devices**, choose the **Source project** and select chats. If you already chose a project in **Project handoff**, click **Devices** there to open **Local network → Send** with that project selected.

**Include project memories** sends eligible summaries from the entire project, including linked folders and chats outside the selection. Chat transfers include titles, user and assistant text and timestamps. They skip attachment files, separate reasoning fields and tool records. Review the source for sensitive information even with automatic masking.

- For a local transfer, choose a private IPv4 address. The first device to connect with the invitation can download. Only allow access on trusted networks.
- In a group, select several recipients. Each refreshes the inbox, chooses a local project, previews and confirms. Limits are 100 chats, 20,000 messages and 32 MiB per batch. Leaving the sending page cancels outstanding transfers.
- Matching histories extend existing copies. Divergent versions stay separate. Review project summaries under **Project handoff → Review**. If the queue fills, review some entries and receive the rest again. Archive-wide search and authorized full-library MCP clients can read merged chats. A recipient using two-way sync or backup only will also upload those chats to its own storage.

## Coverage and recovery

Full sync includes archived chats, stored reasoning, tool messages, saved attachment originals, titles, tags, stars, project attribution, valid marks, proposals and handoff progress linked to messages. Incoming chats appear as imports under separate source projects. They grant no local folder access and do not sign in to AI tools or resume native sessions. A missing original cannot be restored from its filename. App settings, access grants, client runtimes, drafts and operational logs stay local.

Each device has its own encrypted index. Limits are 512 MiB per chat archive and 200 MiB per attachment. Changed chats use 8 MiB blocks with AES-256-GCM encryption. An HTTPS ZIP can be up to 8 GiB and is downloaded in full unless a scheduled request gets an unchanged ETag response. Prefer incremental sync for large archives. Use the [existing restore workflow](guide.md#backup-and-restore) for ordinary chat ZIPs and local database snapshots.

Deletions remain local. A copy on another device may be pulled again. Previously published chats and older encrypted blocks can continue to use space. Keep an independent backup before cleanup. A missing block or wrong code prevents the affected chat from importing. Use **Sync now** on the original publisher to check its current records and replace missing blocks, then retry on the receiver. After restoring an older local snapshot, two-way sync checks other devices and earlier published versions again.
