# Setting up the door

The KlubHub Promoter door is a web app. It is not in the App Store or Google
Play: each phone opens it from your own KlubHub address and can add it to its
home screen. It works without signal once the guest list is loaded.

## What you need

- KlubHub Promoter at an `https://` address the phones can open. The camera and
  offline mode do not work without `https`, and `localhost` only works on the
  computer itself. If KlubHub runs on your own computer or a private server, see
  [phone access](./SELF-HOSTING.md). The laptop and the phone do not have to be on the same Wi-Fi.
- One phone or tablet per person at the door.

## Before the night

1. On your computer, open **EVENTS → the night → DOOR**.
2. Under **ADD A DOOR PHONE**, name the phone and press **SHOW SETUP CODE**.
3. Scan the QR code with the phone's camera and follow the steps there.
   - **Android:** press **SET UP THIS PHONE**, then **INSTALL THE DOOR APP** if it is offered.
   - **iPhone:** tap **Share → Add to Home Screen**, open **Door** from the home
     screen and type the code there. An app on the iPhone home screen does not
     share data with Safari, so set it up inside the app.
4. When a phone has used the code, the computer asks if it is yours. Compare the
   key fingerprint with the one below the PIN pad on the phone. If they differ, or
   the phone says the code does not work, press **NO, REVOKE IT** and make a new code.
5. Press **GENERATE STAFF PIN** and tell it to the door team in person. Generate
   a manager PIN too: it is needed to add a guest at the door.
6. On each phone, enter the staff PIN **while it has internet**. The guest list
   downloads.

A code sets up one phone and stops working after 10 minutes. It does not open
the guest list: that needs the PIN. The phone works for that event only, until
6 hours after the event's end time. If the party runs longer, change the end time
in KlubHub and generate a new staff PIN.

## At the door

Search a name or scan a ticket, then admit. Without signal, everything is kept
on the phone and sent when it is back online. Keep the door open on the phone;
logging out needs the PIN and internet to get back in.

Five wrong PINs lock that phone for 15 minutes; the other phones keep working.
If four phones are locked at once, no phone can log in. Phones that are already
open are not affected. The **DOOR** tab names the locked phones, and a new staff PIN
unlocks them.

## Cold nights and gloves

- Use gloves made for touchscreens. With other gloves the phone feels nothing;
  some Android phones have a glove or touch-sensitivity setting that helps.
- Scan tickets instead of typing names where you can.
- A shaky double tap counts once, and every action has **UNDO**.
- The screen stays on while the door is open, if the phone allows it. This uses
  more battery, and cold drains it faster: keep a power bank connected and a
  second phone set up and warm in a pocket.
- Wipe a wet screen dry. Water causes taps nobody made.

## The next night

Make a new code from the new event. Scan it, or press **OTHER EVENT? ENTER A NEW
SETUP CODE** in the door app and type it. The new setup replaces
the old one on the phone; you can then **REVOKE** the old entry in the list.

A browser you registered under **THIS BROWSER** while signed in is not tied to one
event. Neither is a phone added before this version: the list shows **any event**
next to it. Revoke that phone and add it again with a code.

## When someone leaves the team

Removing a member revokes every door phone they added and cancels their unused
setup codes, including phones that others use. Add those again with a new code.
Then generate a new staff PIN, because they may know the old one.

## If a phone is lost

Press **REVOKE** next to it. The next time it is online with the door open, it
erases its guest list. A phone that stays offline cannot learn this. It erases
the list when the door is open after the PIN window has ended, unless door
actions are still waiting to be sent. So choose a PIN end time soon after the
party.

## Emergency erase

If the guest list is at risk, for example because a laptop or door phone was
lost or stolen, an **owner** can press **EMERGENCY ERASE** at the top of the event.
It works before, during and after the event, also from a phone. It needs a
sign-in from the last 15 minutes and the typed event title, and then:

- erases this event's guest data: names, contacts, notes, ticket holders and PINs;
- revokes every door phone and unused setup code, for all events;
- signs everyone out, the owner too.

This can't be undone, and the door can't open again for this event. Afterwards,
sign in again, change passwords that may be known, and add the phones for other
events with new codes.

It does **not** reach:

- a door phone that is offline: it erases its list the next time it is online
  with the door open;
- a browser page that is already open: it shows its names until it is reloaded or closed;
- exported files, and [backups](./OPERATIONS.md#keep-guest-names-out-of-backups) made before;
- the guest lists of your other events, the audience and the ban list.

Practise it once on a test event, so it is not new when you need it. Ask a lawyer
beforehand when you may use it: erasing data that authorities have asked for can
be an offence.

## Who added or revoked a phone

The audit log (table `audit_log`) records who made or cancelled a setup code,
when a phone used it, and who revoked the phone, as `door_device.*` entries. They
hold the phone's id, not its name. There is no screen for the log yet.
