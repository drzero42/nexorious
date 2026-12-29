import type { APIRoute } from "astro";

// /.well-known/security.txt (RFC 9116): reports go through GitHub's private
// vulnerability reporting only, so it names no email address and no key.
// Expires is written when the site is built, about 11 months ahead, so each
// deploy renews it; RFC 9116 asks for less than a year.
const repo = "https://github.com/drzero42/nexorious";
const validFor = 335 * 24 * 60 * 60 * 1000;

export const GET: APIRoute = () => {
  const expires = new Date(Date.now() + validFor).toISOString().replace(/\.\d+Z$/, "Z");
  const body = [
    `Contact: ${repo}/security/advisories/new`,
    `Expires: ${expires}`,
    `Policy: ${repo}/blob/main/SECURITY.md`,
    "Preferred-Languages: en",
    "Canonical: https://nexorious.org/.well-known/security.txt",
    "",
  ].join("\n");
  return new Response(body, { headers: { "Content-Type": "text/plain; charset=utf-8" } });
};
