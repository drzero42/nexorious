---
sidebar:
  order: 9
---

# Notifications

Nexorious can let you know when something needs your attention — a sync's credentials have expired, a job finished, and so on. You set this up under **Notifications** on your profile in two parts:

- **Channels** — where notifications go. A channel is either a browser where you turned on push notifications (see [Push notifications in your browser](#push-notifications-in-your-browser)), or a [Shoutrrr](https://shoutrrr.nickfedor.com/latest/) URL, so any service Shoutrrr supports works here — Telegram, Discord, Slack, Matrix, email, generic webhooks, and [many more](https://shoutrrr.nickfedor.com/latest/services/overview/). Give a Shoutrrr channel a name, paste its URL, and add as many as you like.
- **Events** — which kinds of events you want to hear about, grouped by category, each one a simple on/off switch. There's a reset-to-defaults option if you want to start over.

If you don't set up any channels, nothing is sent; the in-app badges (like the count of Unmatched games) still work regardless.

The **Wishlist** events come from [tracking prices](library.md#tracking-prices). **Price target met** lists every game that became cheap enough in one check, or already was when **Track all** started tracking it. **Listing needs attention** tells you a product you follow is no longer sold. **Seller not answering** tells you when a store stops answering, and once more when it answers again.

The **Sync left games unmatched** event tells you when a sync could not match some games, so you can match or skip them. It names only the games that sync newly left Unmatched: a game that stays Unmatched across syncs is reported once, and a sync that leaves no new ones sends nothing about them.

## Push notifications in your browser

Nexorious can show its notifications as your browser's own notifications, even when no Nexorious tab is open. Clicking one opens the page it is about — the job, the sync page, the Unmatched list or your wishlist — in an open Nexorious tab, or in a new one.

To turn it on, open **Notifications** on your profile in the browser you want them in, choose **Enable on this browser**, and allow notifications when the browser asks. The browser then appears in your channel list, named after the browser and system (for example "Firefox on Linux"). You can rename it, send it a test or remove it there. Push is turned on per browser: do this once in each browser and on each device you want notifications in. Every channel, browser or Shoutrrr, gets the same events you switched on under **Events**.

A few things to know:

- **iPhone and iPad** only offer push notifications to web apps on the Home Screen. In Safari, tap **Share**, then **Add to Home Screen**, open Nexorious from the Home Screen icon, and turn push on from there.
- **Logging out turns push off in that browser.** Log in and choose **Enable on this browser** again to get it back. If someone else logs in to Nexorious in the same browser and turns push on, the browser's notifications go to them instead of you.
- **If you blocked notifications** for Nexorious, the button stays disabled until you allow them again in your browser's site settings (usually behind the icon to the left of the address bar) and reload the page.
- **The button is also disabled** when Nexorious is opened over plain HTTP rather than HTTPS, or in a browser without push support. Ask the person running your instance about HTTPS.
- **A browser that was offline** gets the notifications sent in the last 24 hours when it comes back; older ones are dropped.

## Example: Telegram

A Telegram channel is a single Shoutrrr URL of the form `telegram://<token>@telegram?chats=<chat-id>`. To build one:

1. **Create a bot.** In Telegram, message [@BotFather](https://t.me/BotFather), send `/newbot`, and follow the prompts. It hands you a **bot token** like `123456789:AAExampleTokenString`.
2. **Open a chat with your new bot** (search for the username you gave it).
3. **Generate the URL** with Shoutrrr's helper, which prompts for the token and your chat and prints the finished `telegram://…` string:
   ```bash
   docker run --rm -it nickfedor/shoutrrr generate telegram
   ```
4. **Send your bot a message.** This step is easy to miss and the Shoutrrr docs don't spell it out: after running the command, send your bot any message in Telegram. The bot can only discover your chat ID once it has received a message from you, so without it the generator won't find the chat.
5. **Add the channel** on your profile — paste the `telegram://…` URL, give it a name, and save.

The same pattern works for other services: run `docker run --rm -it nickfedor/shoutrrr generate <service>`, or check the [Shoutrrr documentation](https://shoutrrr.nickfedor.com/latest/services/overview/) for the URL format.

A few things to know about where a channel can send:

- **Some addresses are off limits.** By default a channel can't send to the server's own machine (`localhost`) or to link-local addresses, and the person running your instance may also have blocked private network addresses. A test send to a blocked address fails with a message saying so; ask your admin if you need it allowed.
- **Web-based services always check certificates.** For a service reached over HTTPS, such as Gotify or a webhook, a channel URL's `skiptlsverify` option has no effect. Email (SMTP) and XMPP channels still honour it.
- **MQTT channels are not supported**, because a broker can make the server reserve large amounts of memory.
- **A send has 30 seconds.** A `timeout` option in a channel URL can't extend that.
- **Microsoft Teams** channels need a Power Automate workflow webhook URL. The older Office 365 connector URLs are no longer accepted, so a Teams channel saved in that form has to be [set up again](https://shoutrrr.nickfedor.com/latest/services/chat/teams/).
