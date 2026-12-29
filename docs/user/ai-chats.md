---
sidebar:
  order: 9
---

# Connecting AI chats and agents

Nexorious speaks the [Model Context Protocol](https://modelcontextprotocol.io) (MCP), so an AI chat or agent can browse and manage your collection for you: list and look up games, add or edit them, plan pools, manage tags, review sync matches, and find and fix inconsistencies in your library (say, a wishlisted game you already own). The tools it gets mirror the `nexctl` `game`, `pool`, `tag`, `sync`, and `doctor` commands.

Every connection authenticates with an **API key**. Create one on your [Profile](getting-started.md#your-account) or with `nexctl account api-key generate`, and pick its scope deliberately:

- A **read** key lets the agent see your collection but change nothing. The agent is only offered the read tools; if it tries to change something anyway, it's told it needs a write-scoped key.
- A **write** key lets it make changes too: adding and editing games, editing pools and tags, running syncs, and so on.

Start with a read key if you only want answers about your library, and give each agent its own key so you can revoke it on its own.

Your server administrator can turn MCP off. If a client reports that the server has no MCP endpoint, ask them.

## Connecting over HTTP

Most MCP clients can connect straight to the server:

- **URL:** `https://<your-nexorious-host>/api/mcp`
- **Header:** `Authorization: Bearer <your API key>`

For clients configured with an `mcpServers` JSON file, the entry looks like this (the exact shape varies a little between clients):

```json
{
  "mcpServers": {
    "nexorious": {
      "type": "http",
      "url": "https://nexorious.example.com/api/mcp",
      "headers": { "Authorization": "Bearer nxr_your_key_here" }
    }
  }
}
```

**Open WebUI** (an admin sets this up): under **Settings → Admin → Integrations → External Tool Servers**, add a connection with type **MCP (Streamable HTTP)**, the URL above, auth **Bearer**, and your API key in the **Key** field. Every Open WebUI user who enables the tool acts as the owner of that key, so use a key from an account whose collection they should see.

## Connecting a stdio-only client

Some clients can only launch a local program and talk to it over stdin/stdout. For those, `nexctl mcp serve` forwards each message to the server's `/api/mcp` using the API key of your [nexctl profile](nexctl.md#signing-in). `nexctl mcp config` prints ready-made entries for both routes: a stdio one that runs `nexctl mcp serve`, and the HTTP one above, filled in with your server URL and key. That output contains your API key, so keep it private.

`nexctl account login` stores a write key by default. To run an agent read-only, sign in to a separate profile with a read key and generate the config from it:

```bash
nexctl --profile agent account login --scope read
nexctl --profile agent mcp config
```

The stdio entry then runs `nexctl mcp serve --profile agent`, so the agent gets only the read tools while your own profile keeps its write key. `nexctl --profile agent account logout` revokes the agent's key.

## Custom covers

An agent with a write key can give a game a [custom cover](library.md#custom-covers), or remove it. It sees whether each game's cover is `custom`, `igdb` or `none`, so you can ask it to find the games without one.

The image doesn't go through the chat itself. The agent asks Nexorious for an upload link and sends the image file there, for example with `curl`. The link works without an API key for about 10 minutes, and only for that one game's cover, so don't share it while it works.

This needs an agent that can run commands on a computer that can reach your Nexorious server and has the image file. A chat client that can't run commands can't set a cover; use the web UI or `nexctl` instead.

## What's not available

- **Connecting a storefront** (`sync connect`), and the **import/export, backup, admin, and settings** commands, aren't offered to agents. Connecting a storefront means handing over passwords or tokens, which shouldn't pass through an AI chat. Do these in the web UI or with `nexctl`.
- **Clients that only support OAuth sign-in**, such as claude.ai custom connectors, can't connect. Nexorious authenticates MCP with API keys only.
