# Sync and back up multiple computers

[User guide](guide.md) · [简体中文](devices.zh-CN.md)

**Update both computers to 0.0.28 or later for remote invites and cloud fallback.** Version 0.0.27 supports one-click setup on the same local network. Choose **Devices** at the bottom of the sidebar to open **Device group**. The sidebar shortcut is also available in 0.0.26. On 0.0.25, open **Project handoff → Devices**. An empty archive can receive data. Cross-device features are off by default. MemoDock operates no hub, relay or backup service.

## Start syncing with an invite

Both computers sync their **entire archives** in both directions, including chats, reasoning, attachments, memories and project paths. Deletions stay local. To send just a few chats, [share selected chats](#share-selected-chats).

1. **On the computer you keep online**, choose **Devices → Device group → Start syncing**. MemoDock generates a device name and selects available private addresses and a free port. This computer becomes the hub and hosts encrypted backups with an initial limit of 8 GiB. Two-way sync starts immediately and MemoDock creates an invite.
2. **Send the invite privately to your other computer.** Choose **Copy sync invite** and keep the management page open. The invite works for one device within five minutes. Leaving the page or creating a new invite revokes the unused one.
3. **On the other computer**, open **Devices → I have an invite** and paste it. If you trust the hub, choose **Join &amp; sync**. The app handles the recovery code for you. If the invite expires or you want to add another computer, choose **Add sync device** on the hub and repeat steps 2 and 3 with the new invite.
4. **Check the result and save your recovery code.** Open **Devices → Sync &amp; backup** to check progress and the last successful sync. Once the current run ends, choose **Copy code**, confirm and save the recovery code in a password manager. Open a familiar chat and check its attachments on the other computer.

**Keep sync invites private.** A sync invite (`MD3` for one address or `MD4` for multiple addresses) contains no recovery code. The first device to redeem it receives the key over an encrypted connection and can read the entire synced archive. A regular invite (`MD2`) grants group membership only. Updating the app leaves existing members’ permissions unchanged. A local transfer invite (`MD1`) covers a single transfer.

Keep MemoDock running on the hub. Sync starts on setup, at startup and every five minutes. Review the addresses and verify who sent the invite before joining.

### On different networks

1. If both computers already share a private network, use the steps above. Your network provider may use its own relay. While connected, members learn new addresses from the authenticated hub.
2. To allow incoming internet connections, select **Allow internet access this session** before starting sync, or **Allow internet access** on the invite page of an automatic hub and copy the new invite. This enables eligible public addresses and asks a compatible PCP gateway for a renewable five-minute TCP mapping. MemoDock leaves firewalls unchanged. **Stop internet access** or quit to stop renewals and request release. An address alone does not guarantee reachability.
3. **If direct access fails**, keep both invite pages open. Select **Use my cloud drive** on the hub. Choose a dedicated private sync folder or an HTTPS WebDAV directory and select **Enable fallback**. On the other computer, select the same location and choose **Join via cloud drive**. Use the same unexpired invite. Authorize each computer separately. WebDAV needs listing, read, write and temporary file deletion permissions. Use an app password.
4. Already paired devices can enable fallback under **Advanced** on the hub and **Manage** on the member. While direct connections work, the hub only publishes encrypted routing and membership information. If unreachable, authorized devices can sync encrypted backups via the cloud drive. They prefer direct access again when available. Allow time for the first transfer. Manual transfers and inboxes still require a live connection. Expiry, revocation or failed identity checks do not authorize cloud access.

The provider can see file sizes and timestamps. When removing a device, also revoke its access to the cloud folder. An old recovery code can still decrypt earlier backups. If all host addresses change without a shared channel, a new invite may be needed. Existing standalone cloud settings are preserved.

**Already syncing elsewhere?** Check the current destination under **Devices → Sync &amp; backup**. One-click setup leaves existing settings in place. To switch destinations, save the original recovery code and stop sync on this computer first.

![Devices in the sidebar with Device group, Local network and Sync & backup](images/devices-en.png)

| Goal | Setup |
| --- | --- |
| Sync home and work computers through cloud storage | Choose **Sync &amp; backup**, the same destination and recovery code, and two-way sync on each computer. |
| Back up to your own storage | Use backup only on the source and pull only on the destination. |
| Connect computers on different networks | Use the same invite and enable your own cloud fallback if needed. Manual setup remains available under **Advanced**. |
| Share a few chats or project memories | Choose **Local network → Send** or **Device group → Send to devices**. Preview and merge on the receiving computer. |

## Continuous sync

Skip this setup if you already used **Start syncing**. Follow these steps for a synced folder, WebDAV or a regular device group.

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

**Protect the recovery code.** The recovery code decrypts the entire backup. For manual setup, send and store it separately from the invite. MemoDock cannot recover it. Restrict local account access to `device-sync.json` (recovery code and WebDAV credentials) and `device-group.json` (device identity) in your data directory. Never sync these files. Stopping sync removes local sync settings and the saved code. Your archive and remote data remain intact. Before leaving or disbanding a group you use for sync, save the recovery code elsewhere and stop sync on this computer.

## Host a device group

1. On a trusted computer that stays on, open **Device group → Advanced → Start hub**. In 0.0.25 and 0.0.26, choose **Start hub** directly. Pick a name and a listening address such as `192.168.1.20:43150`. Other computers on that network can use the same address. Binding to `0.0.0.0` covers all IPv4 interfaces. Prefer a private network or VPN interface.
2. For other networks, provide a reachable VPN address, hostname or TCP port mapping. For example, forward `home.example.com:443` to `192.168.1.20:43150` and advertise the former. Use brackets around IPv6 addresses. Keep the hub’s original certificate intact. Restrict firewall access to trusted sources. Never forward the local extension or MCP ports.
3. Choose **Invite device** and send the regular invite privately. On the other computer, choose **I have an invite**, paste it and choose **Join group only**. On older versions, choose **Join group**, enter a distinct name and paste the invite. Invites are single-use and expire in five minutes. Leaving the management page or creating a new invite revokes the previous unused one. Groups support up to 64 devices including the hub. Members reconnect when MemoDock starts.
4. Refresh the member list to check who is online or revoke a member. Devices check in every 20 seconds and appear offline after 45 seconds without a heartbeat. Closing the hub app stops the service. Restarting keeps registration and encrypted backups and clears temporary deliveries. Back up to another location before replacing the hub.

**Backup hosting is off by default for manually configured hubs.** Enable hosting on the hub to store encrypted backups. You can view usage and set a 1, 8, 32 or 128 GiB limit. The default is 8 GiB. Stopping hosting prevents access to backed up files while preserving them. Registration and temporary transfers still work.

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
