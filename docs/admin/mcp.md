---
sidebar:
  order: 12
---

# MCP endpoint for AI agents

The server serves the [Model Context Protocol](https://modelcontextprotocol.io) at `/api/mcp`, so users can connect AI chats and agents to their collection. The [User Guide](../user/ai-chats.md) covers the client side: connection settings, key scopes, and what agents can and can't do.

- **Authentication.** Requests must carry a user's API key as `Authorization: Bearer <key>`. The login cookie is never accepted here. A read-scoped key is only offered the read tools; any change needs a write-scoped key.
- **Turning it off.** Set `MCP_ENABLED=false` (Helm: under `controllers.nexorious.containers.main.env` in your values; NixOS: `services.nexorious.mcp.enable = false`). The route is then not registered at all, and the server sends no MCP-specific reply: a `POST /api/mcp` gets a generic `405` and a `GET` gets `404`. `nexctl mcp serve` reports either one as "this server has no MCP endpoint (disabled via MCP_ENABLED=false, or the server is too old)".
- **Browser origins.** Browser-based clients send an `Origin` header. The server accepts the request only if that origin's host matches the request's `Host`, or the origin is listed in `CORS_ORIGINS`; anything else gets `403`. Desktop and command-line clients send no `Origin` and aren't affected.
- **Reverse proxies.** The endpoint is plain, stateless request/response JSON (no long-lived streams), so a proxy needs no special timeouts or buffering settings. It must pass the original `Host` header through (in nginx, `proxy_set_header Host $host;`). A proxy that rewrites `Host` makes the origin check fail for browser-based clients, unless their origin is in `CORS_ORIGINS`.
