import assert from "node:assert/strict";
import { test } from "node:test";

import { pageSlug, toPage } from "../scripts/sync-docs.mjs";

const tag = "v1.2.3";

test("the H1 becomes the title front-matter and leaves the body", () => {
  const page = toPage("# Nexorious Admin Guide\n\nThis guide is for admins.\n", { tag, file: "admin/index.md" });
  assert.equal(page, '---\ntitle: "Nexorious Admin Guide"\n---\n\nThis guide is for admins.\n');
});

test("the title joins the front-matter a page already has", () => {
  const page = toPage("---\nsidebar:\n  order: 3\n---\n\n# Planning\n\nPools.\n", { tag, file: "user/planning.md" });
  assert.equal(page, '---\ntitle: "Planning"\nsidebar:\n  order: 3\n---\n\nPools.\n');
});

test("a guide page's slug is its path in docs/, and a guide's index is the guide", () => {
  assert.equal(pageSlug("user/index.md"), "user");
  assert.equal(pageSlug("admin/helm.md"), "admin/helm");
  assert.equal(pageSlug("browser-helper-privacy.md"), "privacy/browser-helper");
  assert.equal(pageSlug("observability.md"), null);
  assert.equal(pageSlug("user/notes.txt"), null);
});

test("a link to another guide page becomes its page, keeping the section", () => {
  const page = toPage(
    "# T\n\nSee [sync](sync.md), the [Admin Guide](../admin/index.md) and [nexctl](../admin/command-line.md#nexctl-the-api-client).\n",
    { tag, file: "user/index.md" },
  );
  assert.match(page, /\[sync\]\(\/user\/sync\/\)/);
  assert.match(page, /\[Admin Guide\]\(\/admin\/\)/);
  assert.match(page, /\[nexctl\]\(\/admin\/command-line\/#nexctl-the-api-client\)/);
});

test("a link to any other repository file points at it on GitHub at the release tag", () => {
  const page = toPage("# T\n\n[chart](../../deploy/helm/README.md#cnpg) and [ADR](../adr/0001.md)\n", {
    tag,
    file: "admin/helm.md",
  });
  assert.match(page, /\(https:\/\/github\.com\/drzero42\/nexorious\/blob\/v1\.2\.3\/deploy\/helm\/README\.md#cnpg\)/);
  assert.match(page, /\(https:\/\/github\.com\/drzero42\/nexorious\/blob\/v1\.2\.3\/docs\/adr\/0001\.md\)/);
});

test("a link to a repository directory points at its tree on GitHub", () => {
  const page = toPage("# T\n\n[rules](../../deploy/observability/)\n", { tag, file: "admin/monitoring.md" });
  assert.match(page, /\(https:\/\/github\.com\/drzero42\/nexorious\/tree\/v1\.2\.3\/deploy\/observability\/\)/);
});

test("same-page anchors and absolute URLs are left alone", () => {
  const body = "[First run](#first-run) [policy](https://github.com/drzero42/nexorious/blob/main/docs/browser-helper-privacy.md)\n";
  assert.equal(toPage(`# T\n\n${body}`, { tag, file: "admin/index.md" }), `---\ntitle: "T"\n---\n\n${body}`);
});

test("links inside fenced code blocks are left alone", () => {
  const fenced = "```md\n[x](helm.md)\n```\n";
  assert.match(
    toPage(`# T\n\n${fenced}[y](helm.md)\n`, { tag, file: "admin/index.md" }),
    /```md\n\[x\]\(helm\.md\)\n```\n\[y\]\(\/admin\/helm\/\)/,
  );
});

test("a file with no H1 is refused", () => {
  assert.throws(() => toPage("no heading here\n", { tag, file: "user/index.md" }), /no H1/);
});

test("under a base path, a link to a published doc becomes its page below the base", () => {
  const page = toPage(
    "# T\n\nThe [policy](../../browser-helper-privacy.md) and [nexctl](../command-line.md#nexctl-the-api-client).\n",
    { tag, base: "/help/", file: "admin/sub/x.md" },
  );
  assert.match(page, /\[policy\]\(\/help\/privacy\/browser-helper\/\)/);
  assert.match(page, /\[nexctl\]\(\/help\/admin\/command-line\/#nexctl-the-api-client\)/);
});

test("under a base path, links to other repository files still point at GitHub", () => {
  const page = toPage("# T\n\n[chart](../../deploy/helm/README.md)\n", { tag, base: "/help/", file: "admin/helm.md" });
  assert.match(page, /\(https:\/\/github\.com\/drzero42\/nexorious\/blob\/v1\.2\.3\/deploy\/helm\/README\.md\)/);
});
