import assert from "node:assert/strict";
import { test } from "node:test";

import { toPage } from "../scripts/sync-docs.mjs";

const tag = "v1.2.3";

test("the H1 becomes the title front-matter and leaves the body", () => {
  const page = toPage("# Nexorious Admin Guide\n\nThis guide is for admins.\n", tag);
  assert.equal(page, '---\ntitle: "Nexorious Admin Guide"\n---\n\nThis guide is for admins.\n');
});

test("a link to a published doc becomes its page, keeping the section", () => {
  const page = toPage(
    "# T\n\nSee the [User Guide](user-guide.md) and [nexctl](admin-guide.md#nexctl-the-api-client).\n",
    tag,
  );
  assert.match(page, /\[User Guide\]\(\/user-guide\/\)/);
  assert.match(page, /\[nexctl\]\(\/admin-guide\/#nexctl-the-api-client\)/);
});

test("a link to any other repository file points at it on GitHub at the release tag", () => {
  const page = toPage("# T\n\n[chart](../deploy/helm/README.md#cnpg) and [ADR](adr/0001.md)\n", tag);
  assert.match(page, /\(https:\/\/github\.com\/drzero42\/nexorious\/blob\/v1\.2\.3\/deploy\/helm\/README\.md#cnpg\)/);
  assert.match(page, /\(https:\/\/github\.com\/drzero42\/nexorious\/blob\/v1\.2\.3\/docs\/adr\/0001\.md\)/);
});

test("same-page anchors and absolute URLs are left alone", () => {
  const body = "[First run](#first-run) [policy](https://github.com/drzero42/nexorious/blob/main/docs/browser-helper-privacy.md)\n";
  assert.equal(toPage(`# T\n\n${body}`, tag), `---\ntitle: "T"\n---\n\n${body}`);
});

test("links inside fenced code blocks are left alone", () => {
  const fenced = "```md\n[x](admin-guide.md)\n```\n";
  assert.match(toPage(`# T\n\n${fenced}[y](admin-guide.md)\n`, tag), /```md\n\[x\]\(admin-guide\.md\)\n```\n\[y\]\(\/admin-guide\/\)/);
});

test("a file with no H1 is refused", () => {
  assert.throws(() => toPage("no heading here\n", tag), /no H1/);
});

test("under a base path, a link to a published doc becomes its page below the base", () => {
  const page = toPage(
    "# T\n\nThe [policy](browser-helper-privacy.md) and [nexctl](admin-guide.md#nexctl-the-api-client).\n",
    tag,
    "/help/",
  );
  assert.match(page, /\[policy\]\(\/help\/privacy\/browser-helper\/\)/);
  assert.match(page, /\[nexctl\]\(\/help\/admin-guide\/#nexctl-the-api-client\)/);
});

test("under a base path, links to other repository files still point at GitHub", () => {
  const page = toPage("# T\n\n[chart](../deploy/helm/README.md)\n", tag, "/help/");
  assert.match(page, /\(https:\/\/github\.com\/drzero42\/nexorious\/blob\/v1\.2\.3\/deploy\/helm\/README\.md\)/);
});
