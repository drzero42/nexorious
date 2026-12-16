---
sidebar:
  order: 9
---

# Notifications

Nexorious can let you know when something needs your attention — a sync's credentials have expired, a job finished, and so on. You set this up under **Notifications** on your profile in two parts:

- **Channels** — where notifications go. Each channel is a [Shoutrrr](https://shoutrrr.nickfedor.com/latest/) URL, so any service Shoutrrr supports works here — Telegram, Discord, Slack, Matrix, email, generic webhooks, and [many more](https://shoutrrr.nickfedor.com/latest/services/overview/). Give the channel a name, paste its URL, and add as many as you like.
- **Events** — which kinds of events you want to hear about, grouped by category, each one a simple on/off switch. There's a reset-to-defaults option if you want to start over.

If you don't set up any channels, nothing is sent; the in-app badges (like the sync review count) still work regardless.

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
