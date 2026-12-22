## Fixes in 0.3.1

- 0.3.0 did not open on macOS older than 26. 0.3.1 is built for macOS 13 or later; it was opened on macOS 15 only, not tried on 13 or 14.
- A folder that takes too long to measure in Space shows **Not measured**, not **Protected access unavailable**, and still opens.
- Folders such as Mail and Messages under Library no longer have a checkbox that Move to Trash then skipped: they show **Off limits**.
- Quitting Burrow while it cleans or moves items to the Trash no longer loses the removal history: Burrow finishes the item in hand, then quits.
- With the newer Mole inside, Scan no longer lists the AWS CLI credential cache, kubectl's credential plugin caches or the SonarScanner keystore and truststore.
- The newer Mole also lists some app caches that Scan did not list before, such as Notion's and Figma's. They are under **App Caches**, selected by default: look through the list before you press **Clean**.
- Status no longer shows "0:00 remaining" for the battery, and marks a Trash size that may be low with **≥**.

New in Space: open a folder and press **Measure again** to see, under **Since last Measure**, what grew or shrank.

## Status in the menu bar

Open Burrow's **Status** tab. Under **Show in menu bar**, turn on any of **CPU**, **Memory**, **Network**, or **Temperature**.

Click an item in the macOS menu bar to see its latest reading and up to 60 seconds of history. Enabled items keep monitoring while the Burrow window is closed.

## Install

Burrow runs on Macs with Apple Silicon and macOS 13 or later.

1. Download the `.dmg` and `SHA256SUMS` below. To check the download, run `shasum -a 256 -c SHA256SUMS` in Terminal, in the folder holding both: it prints `OK`.
2. Open the `.dmg` and drag Burrow to Applications.

## First open: Open Anyway

Burrow is free and has no paid Apple developer account, so it is signed ad hoc and not notarized. macOS blocks it the first time you open it. To allow it:

1. Open Burrow from Applications. macOS says it cannot check or verify Burrow: close that message with **Done** or **OK**, not **Move to Trash**.
2. Open **System Settings › Privacy & Security**, scroll down to **Security**, and click **Open Anyway** next to the message about Burrow. The button shows for about an hour after you tried to open Burrow.
3. Enter your login password, then confirm with **Open Anyway** (or **Open** on macOS 13 and 14).

Or, in Terminal, remove the quarantine macOS put on the download, then open Burrow as usual:

```sh
xattr -dr com.apple.quarantine /Applications/Burrow.app
```

Do this again for every new version.

## Full Disk Access, after every update

Burrow works without Full Disk Access but cannot read some places, such as the Trash; Clean and Space show **Protected access unavailable** for them. Each version has a new ad hoc signature, so macOS treats it as a new app and the access you gave the last one no longer applies. After installing a new version:

1. Open **System Settings › Privacy & Security › Full Disk Access**.
2. If Burrow is in the list, select it and remove it with **−**.
3. Click **+**, choose Burrow in Applications, and turn it on.
4. Quit and reopen Burrow.

## Space moves to the Trash, never deletes

Space shows what takes up your disk and moves only what you pick to the Trash. Anything it moved can be put back: open the Trash in Finder, select it and choose **Put Back**. The disk space comes back only when you empty the Trash.

You can pick only items inside your home folder, and never the home folder itself or what sits directly in it, such as Documents or Downloads: pick inside those instead. What Clean already empties, such as caches and logs, shows **Clean handles this**, and an item a running app uses, such as Docker's data while Docker is open, stays locked until you quit the app. What Burrow protects, such as mail, messages, keychains, iCloud Drive and its own data, shows **Off limits**, as does a folder that holds any of it, such as Application Support. Items outside your home folder, such as Applications or System Library, show **Reveal only**: Burrow shows them in Finder and leaves them to you.
