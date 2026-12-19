# AgeDesk: quick guide

AgeDesk **locks** files so only the people you choose can open them, and **unlocks** files people send you. It works without the internet.

## First time
1. Open AgeDesk. Follow the short setup. It asks you to choose a **vault passphrase**: a few random words you can remember, such as `tulip river candle 47 shelf`. Do not reuse a password from anywhere else.
2. AgeDesk creates **your key**. It has two halves: the **public key** (safe to give to anyone, like an address) and the **secret key** (stays in your vault; **never share it**, never email it, never type it into a website).
3. **Back up your key now** (My keys → Backup) to a USB stick or another safe place, then use "Test it". If you lose the computer and the backup, your locked files can never be opened again by anyone.

## Lock a file or folder
1. Click **Encrypt** (or drag the file onto AgeDesk).
2. Choose who may open it: pick people from **Contacts**, tick **Include myself** if you want to open it too.
3. Click **Lock**. You get a new file ending in `.age` next to the original. Send that file. The original stays where it was, unless you chose to remove it.

## Unlock a file
1. Double-click the `.age` file, or click **Decrypt** and drop it in.
2. Enter your vault passphrase if AgeDesk asks. AgeDesk finds the right key by itself.
3. Click **Unlock**. The opened file appears next to the `.age` file. A locked folder opens as a folder.

If the file was locked with a **passphrase** instead of a key, the sender must tell you that passphrase **by phone or in person, not in the same message** as the file.

## Give people your public key
My keys → your key → **Copy public key**. It starts with `age1pq1…`. It is safe to put in an email. Ask colleagues for theirs and add them in **Contacts**.

## If a file won't open
- "No key of yours can open this": it was locked for someone else, or for a different key of yours. Ask the sender to lock it again for your **current** public key.
- "Wrong passphrase": check capital letters and spaces. The vault passphrase and a file passphrase are different things.
- "Damaged or not an age file": the file changed on the way (copy it again from the original, check it was not cut short). Use **Inspect** to see what it is.
- Nothing helps: do not retry endlessly; send the sender a screenshot of the message (it contains no secrets) or ask IT.

## Good habits
- Lock AgeDesk (the lock button) when you walk away. It also locks itself after a while.
- When you copy a secret, AgeDesk clears the clipboard after about 45 seconds.
- Keep your backup and your passphrase in **different** places.
- A file you unlocked is an ordinary, readable file. Delete it when you are done, and do not leave it on a shared computer.
- Never share your **secret key** or your **vault passphrase**, even with IT or "support". Nobody legitimate needs them.

*Version 0.1.0. More: `README.md`. Security questions: `SECURITY.md`.*
