# StarAfter ⭐ maintainer handbook

[简体中文](maintainer.zh-CN.md) · [Downloads](../DOWNLOADS.md) · [Verification](signing.md)

## Separate the roles

A normal installation needs StarAfter only. All three binaries share VERSION. Use the executable for your OS and architecture in place of `key-manager` or `release-assistant` below. Choose `--gui` for the desktop, `--menu` for a terminal or `--help` for the CLI. Desktop mode needs a trusted local Python 3 with Tk. Terminal and CLI operate directly in Go. Use `--lang en` or `--lang zh` to override detection. Read-only calls accept `--json`. Sensitive operations require a person at a dialog or a terminal typing YES. Never put credentials on the command line.

Use Key Manager on a dedicated offline machine or select `temporary` on a temporarily disconnected one. Disconnect networking, VPNs, virtual adapters and proxies. Run `offline`. Network checks do not alter settings or establish OS integrity. During offline operations the guard rechecks every two seconds and stops on uncertainty, reconnection or five minutes of inactivity. Eject drives, exit, then reconnect. Clear terminal scrollback and print jobs. Go clears mutable key buffers. Copies in swap, input methods, print queues or Python cannot be ruled out.

Keep Release Assistant on the online computer. Only transfer the publisher public key to the offline computer and reviewed public material back. Never give a root vault, password, recovery code, drive or recovery receipt to GitHub or an AI.

## Check isolation

The single USB wizard opens live diagnostics. Otherwise select **Check isolation**. Only this screen rechecks every three seconds. Uncheck the option to pause it or use **Check now**. Choose the next operation yourself after the checks pass. The tool never retries a sensitive action, changes adapter or proxy settings, or probes external hosts.

- Red blockers and amber unknown results prevent unlocking. Disconnect Wi-Fi, Ethernet and VPNs. Stop the named virtual network or tunnel. If a default or /1 split route remains, review its network or VPN before continuing.
- Check the Windows manual proxy and setup script under Settings → Network & Internet → Proxy. If proxy variables appear, quit the proxy app and reopen the tool without those variables. Only their names are displayed.
- Blue notes for disconnected adapters retaining only link-local addresses require no action. Active interfaces block unlocking even without a default route, as do other retained addresses and unresolved checks.
- `key-manager offline --lang en --json` returns `result.ready` and detailed `result.checks`. A failed check exits nonzero. Remove adapter names before sharing the output.

## Single USB mode

One removable disk is a single point of failure. A lost or damaged vault cannot be recovered from the recovery card alone. Verify encryption and exclude synced folders yourself. The default still uses two removable drives. Select `--storage single-usb` with `init`, `drill` or `reset` and leave the internal folder empty.

For portable use, put the program alongside `private` and `public` folders on the encrypted USB drive. Use `starafter-key-manager.exe --gui --single-usb` to prefill these locations. Confirm the risk offline and store the root vault under `private`. Initialization checks the saved bytes but cannot authorize signing. Close the tool and reinsert the same drive. Run a separate recovery drill with both the master password and the independently stored recovery card. Keep the signed receipt under `public` offline. Only transfer individually reviewed public key and policy files. The single-device receipt identifies the original drive and cannot represent a two-drive drill.

## Optional Windows USB and internal backup

The default uses two encrypted removable disks. Owners who accept retaining an encrypted backup on the machine after reconnecting can select a separate internal physical disk. Both volumes must have full BitLocker encryption and active protection. Run `starafter-key-manager.exe pair --drive F:\ --local-backup E:\` with the actual folders for a read-only check. If access is denied, review `manage-bde -status` for both volumes in a trusted administrator terminal. The app must also be able to check both volumes. It does not request elevation or change encryption. See Microsoft's [ConversionStatus](https://learn.microsoft.com/en-us/windows/win32/secprov/getconversionstatus-win32-encryptablevolume) and [ProtectionStatus](https://learn.microsoft.com/en-us/windows/win32/secprov/getprotectionstatus-win32-encryptablevolume) references.

Set the optional internal folder in `init`, `drill` or `reset` using `--local-backup`. Leave it blank for two removable disks. The removable primary remains required for signing. Use an internal copy for drills or rebuilding with a replacement USB disk only. Both copies need both recovery checks. Keep both folders outside any synchronized location.

## Root and recovery

1. For the default mode prepare two separate encrypted removable disks and an independent local output folder. Run `devices --drive PATH` on each. Verify disk encryption yourself. Two partitions on a disk count as one device. Unknown device identity stops the operation. Exclude repositories, network and cloud folders. Set `STARAFTER_SYNC_ROOT` to any additional synced paths using your system path list separator. Check for unknown sync clients manually.
2. Choose `init` with the first drive and the output folder. Use at least 14 password characters. Transcribe the recovery card or select PRINT and approve printing to a controlled local USB printer. Retype the code. Insert drives in sequence. Each encrypted file must reopen with both credentials and pass a signing test. A single interrupted copy cannot activate the root.
3. Leave `root-*.vault` on the encrypted disks. The `verified-*.json` receipt enables signing for this generation. Transfer only the independently verified `root-*.pub`. Separate both drives, password and recovery card.
4. Every 90 days run `drill` with the first file and its drive folder, followed by the other drive. For damage or a forgotten password, use `reset` with a surviving file and either credential. Replace both backups, receipt and recovery card. Old credentials can still open old files. Retire them safely after verification. A card alone cannot recover a lost key.
5. `health` reads the last local drill and authorization or accepts `--root` and `--policy`. Warnings start at 30, 14, 7 and 1 days. Expiry blocks new signing. `policies` lists authorizations and `history` lists redacted events. Each app keeps its local records under `~/.starafter-maintainer`. Reminders appear when using the tool.

## Authorizations and incidents

1. Run `publisher` in Release Assistant to create an encrypted publisher vault and independent card in a private location. Carry only its public key to the offline machine and verify the fingerprint independently.
2. Use `authorize` with root vault, receipt, publisher public key and destination. The first policy can omit the previous policy. Thereafter bring the latest one every time. The default is 180 days, configurable from 1 through 730. Supply an independently verified timestamp CA via `--ca` in PEM format. Check the public policy before signing. Revocations carry forward.
3. Set `internal/update/root.pub` and `internal/update/trust.json` to the approved public key and policy. UNCONFIGURED builds support rehearsal only. Review the source and workflows before approving a commit and protected version tag. Every renewal, rotation or revocation increases the policy epoch. Prepare a replacement publisher in the standby slot before expiry. Test before switching. A policy names one active publisher. Retire the old slot after transition.
4. On exposure, pause affected workflows and remove the affected secret. Use offline `revoke` for a single SHA-256 digest of an artifact or signed statement, a whole v-prefixed version, or the publisher public key. Distribute the newer policy, rotate as needed and review older files. Revoking a publisher also blocks its historical signatures. A compromised root requires an independent trust reset. Take the latest policy to offline verifiers manually.

## Production workflow

1. Review `release-assistant preview --repo . --targets all`, the test report and `python tools/pipeline.py notes --out PATH`. Write reports outside the source tree. Select subsets such as `starafter/windows,key-manager/darwin`. Only a clean checkout matching a reviewed stable VERSION tag is eligible. Keep prereleases separate.
2. Protect the `signed-release` environment of sadalsuud233/StarAfter. Require reviewers, restrict it to protected version tags and check Actions, release asset additions and permissions to update download status on main. Run `status` to review the admin account, repository and environment. Configure `STARAFTER_TSA_URL` with your HTTPS timestamp service. Keep private keys out of arguments and logs.
3. Select `upload` with the trusted public root, tag, slot A or B and publisher vault. Confirm the environment secret upload via gh stdin and the protected signing probe. Slots correspond to `STARAFTER_SIGNING_SEED` and `STARAFTER_SIGNING_SEED_B`. For manual setup use `manual` while disconnected to export the plaintext publisher seed to verified encrypted removable media. Import securely, remove the export and run `probe`. Never do this with a root key.
4. Review the probe on GitHub. Use `check-probe` with its run ID and random challenge. Use `prepare` to produce a 24-hour plan, check version, commit, publisher, permissions, tests and targets and confirm `dispatch`. Review protected signing jobs on GitHub. A tag push alone cannot publish. A retry needs a new plan.
5. Shared verification, custody and packaging failures gate affected targets. Platform and UI checks run independently. Each group has two binaries, one ZIP, its signature and checksums. The workflow downloads and verifies the uploads and refreshes availability. Conflicting names require individual review. Use `postcheck` for public ZIPs or `verify` for local files. Review Actions diagnostics and reports. Repositories prohibiting asset additions or direct updates to main need compatible settings or manual status changes.

## Evidence and historical releases

The inner manifest and outer ZIP receive separate RFC 3161 timestamps. Actions retains `history-*.json` for 30 days per group. Inspect both complete public statements and hashes, then use `endorse` after independent review. Supply the detached catalog with `verify --catalog` in Release Assistant. Both statements must be covered.

If unavailable, inspect each public `review-*.json` offline. Independently reproduce the signed statement digest and check version, target, publisher and source. Stop if uncertain. Confirm each with `endorse` and place a JSON array of signed public catalogs in `STARAFTER_CATALOGS`. Disable the timestamp endpoint during the deterministic fallback and freeze all inputs. Approve the inner statement first, rebuild, approve the outer one, then obtain new release approval with both catalogs. Invalid or conflicting evidence stops verification.

Use `python tools/audit_legacy.py FOLDER` to prepare separate historical audit files. Inspect the tag, source differences, release records and each original asset. Requests alone grant no trust. Sign approved entries via `endorse`. Use `verify` in Key Manager to check offline. Release Assistant can `resign` reviewed historical files without changing their bytes and `archive` verifies the detached proof. Historical review never permits new publication, downgrades or revoked assets. Expiry leaves installed applications running.
