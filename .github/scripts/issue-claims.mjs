// Issue claims: who is working on which issue (CONTRIBUTING.md).
//
// An issue is taken when it has an assignee or an open PR that closes it.
// Contributors without write access can't assign themselves, so a comment of
// `/assign` claims a free issue and `/unassign` releases it. A claim with no
// open PR gets a reminder after REMIND_AFTER_DAYS and is released once it is
// RELEASE_AFTER_DAYS old and the reminder has stood for NOTICE_DAYS. The
// holder commenting `/assign` again restarts the clock. Maintainers are held
// to the same rules; `epic` issues are exempt, since no single PR closes one.
//
// Modes (first argument):
//   command   handle an /assign or /unassign issue comment
//   expire    remind and release stale claims (daily)
//   check-pr  warn on a PR that closes an issue someone else has claimed
//
// The decisions are pure functions, exported for the tests; the rest talks to
// the GitHub API with the workflow's token. Untrusted text (comment bodies)
// arrives only through the environment.

import { pathToFileURL } from 'node:url';

const DAY = 24 * 60 * 60 * 1000;
export const REMIND_AFTER_DAYS = 7;
export const RELEASE_AFTER_DAYS = 14;
export const NOTICE_DAYS = 7;
const EXEMPT_LABELS = ['epic'];

const reminderMarker = (login) => `<!-- issue-claim-reminder @${login} -->`;
const CONFLICT_MARKER = '<!-- issue-claim-conflict -->';

// The command in a comment: its first non-blank line must be exactly
// `/assign` or `/unassign`, so prose that mentions the command doesn't count.
export function parseCommand(body) {
  const first = (body ?? '').split(/\r?\n/).find((l) => l.trim() !== '');
  const cmd = first?.trim();
  if (cmd === '/assign') return 'assign';
  if (cmd === '/unassign') return 'unassign';
  return null;
}

// When login's current claim started: their latest assignment, or their latest
// `/assign` comment if that is later (a renewal).
export function claimStart(events, comments, login) {
  const times = [
    ...events
      .filter((e) => e.event === 'assigned' && e.assignee?.login === login)
      .map((e) => e.created_at),
    ...comments
      .filter((c) => c.user?.login === login && parseCommand(c.body) === 'assign')
      .map((c) => c.created_at),
  ].map((t) => new Date(t));
  return times.length ? new Date(Math.max(...times)) : null;
}

// When login was last reminded about this claim, if after since.
export function reminderSince(comments, login, since) {
  const times = comments
    .filter((c) => c.user?.type === 'Bot' && (c.body ?? '').includes(reminderMarker(login)))
    .map((c) => new Date(c.created_at))
    .filter((t) => t > since);
  return times.length ? new Date(Math.max(...times)) : null;
}

// What to do with one claim. An open PR keeps it; otherwise it is reminded
// once, then released when both the claim is old enough and the reminder has
// given NOTICE_DAYS of warning (a PR closed late in a claim still gets them).
export function claimDecision({ start, reminder, hasOpenPR, now }) {
  if (hasOpenPR) return { action: 'keep' };
  if (!reminder) {
    if (now - start < REMIND_AFTER_DAYS * DAY) return { action: 'keep' };
    const releaseAt = new Date(Math.max(start.getTime() + RELEASE_AFTER_DAYS * DAY, now.getTime() + NOTICE_DAYS * DAY));
    return { action: 'remind', releaseAt };
  }
  const releaseAt = new Date(Math.max(start.getTime() + RELEASE_AFTER_DAYS * DAY, reminder.getTime() + NOTICE_DAYS * DAY));
  return now >= releaseAt ? { action: 'release' } : { action: 'keep' };
}

// The issues a PR closes that are claimed by someone other than its author.
export function conflicts(prAuthor, issues) {
  return issues.filter((i) => i.assignees.length > 0 && !i.assignees.includes(prAuthor));
}

// --- GitHub API ---

const API = 'https://api.github.com';

async function gh(path, { method = 'GET', body } = {}) {
  const res = await fetch(path.startsWith('http') ? path : `${API}${path}`, {
    method,
    headers: {
      authorization: `Bearer ${process.env.GITHUB_TOKEN}`,
      accept: 'application/vnd.github+json',
      'x-github-api-version': '2022-11-28',
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${await res.text()}`);
  return { data: res.status === 204 ? null : await res.json(), link: res.headers.get('link') };
}

async function ghAll(path) {
  const out = [];
  let next = `${path}${path.includes('?') ? '&' : '?'}per_page=100`;
  while (next) {
    const { data, link } = await gh(next);
    out.push(...data);
    next = link?.match(/<([^>]+)>;\s*rel="next"/)?.[1];
  }
  return out;
}

async function graphql(query, variables) {
  const { data } = await gh('/graphql', { method: 'POST', body: { query, variables } });
  if (data.errors) throw new Error(`GraphQL: ${JSON.stringify(data.errors)}`);
  return data.data;
}

const repo = () => process.env.REPO;
const comment = (number, body) => gh(`/repos/${repo()}/issues/${number}/comments`, { method: 'POST', body: { body } });
const contributing = () => `https://github.com/${repo()}/blob/main/CONTRIBUTING.md#claiming-an-issue`;
const day = (d) => d.toISOString().slice(0, 10);

async function openPRsClosing(number) {
  const [owner, name] = repo().split('/');
  const data = await graphql(
    `query($owner: String!, $name: String!, $number: Int!) {
      repository(owner: $owner, name: $name) { issue(number: $number) {
        closedByPullRequestsReferences(first: 20, includeClosedPrs: false) { nodes { number state } }
      } }
    }`,
    { owner, name, number },
  );
  return data.repository.issue.closedByPullRequestsReferences.nodes.filter((p) => p.state === 'OPEN');
}

// --- modes ---

async function handleCommand() {
  const number = Number(process.env.ISSUE_NUMBER);
  const login = process.env.COMMENT_AUTHOR;
  if (process.env.COMMENT_AUTHOR_TYPE === 'Bot') return;
  const cmd = parseCommand(process.env.COMMENT_BODY);
  if (!cmd) return;

  const { data: issue } = await gh(`/repos/${repo()}/issues/${number}`);
  const holders = issue.assignees.map((a) => a.login);

  if (cmd === 'unassign') {
    if (!holders.includes(login)) {
      await comment(number, `@${login} you aren't assigned to this issue, so there was nothing to release.`);
      return;
    }
    await gh(`/repos/${repo()}/issues/${number}/assignees`, { method: 'DELETE', body: { assignees: [login] } });
    await comment(number, `@${login} released this issue; it is free for anyone to claim with \`/assign\`.`);
    return;
  }

  if (issue.state !== 'open') {
    await comment(number, `@${login} this issue is closed, so it can't be claimed.`);
    return;
  }
  if (holders.includes(login)) {
    await comment(
      number,
      `@${login} this issue is already yours. Your claim now runs ${RELEASE_AFTER_DAYS} days from today, or for as long as an open PR closes it.`,
    );
    return;
  }
  if (holders.length > 0) {
    await comment(
      number,
      `@${login} this issue is already claimed by ${holders.map((h) => `@${h}`).join(', ')}. ` +
        `Ask them here before starting on it, or pick a free issue ([how claims work](${contributing()})).`,
    );
    return;
  }

  const { data: updated } = await gh(`/repos/${repo()}/issues/${number}/assignees`, {
    method: 'POST',
    body: { assignees: [login] },
  });
  if (!updated.assignees.some((a) => a.login === login)) {
    await comment(number, `@${login} GitHub wouldn't assign this issue to you. A maintainer will assign it by hand.`);
    return;
  }
  await comment(
    number,
    `@${login} this issue is yours. Open a draft PR with \`Closes #${number}\` early: ` +
      `the claim lasts as long as an open PR closes the issue, and is otherwise released after ${RELEASE_AFTER_DAYS} days ` +
      `(with a reminder first). Comment \`/unassign\` if you stop working on it.`,
  );
}

async function expireClaims() {
  const now = new Date();
  const issues = (await ghAll(`/repos/${repo()}/issues?state=open&assignee=*`)).filter(
    (i) => !i.pull_request && !i.labels.some((l) => EXEMPT_LABELS.includes(l.name)),
  );
  for (const issue of issues) {
    const holders = issue.assignees.filter((a) => a.type !== 'Bot').map((a) => a.login);
    if (holders.length === 0) continue;
    const hasOpenPR = (await openPRsClosing(issue.number)).length > 0;
    if (hasOpenPR) continue;
    const events = await ghAll(`/repos/${repo()}/issues/${issue.number}/events`);
    const comments = await ghAll(`/repos/${repo()}/issues/${issue.number}/comments`);
    for (const login of holders) {
      const start = claimStart(events, comments, login);
      if (!start) continue;
      const reminder = reminderSince(comments, login, start);
      const decision = claimDecision({ start, reminder, hasOpenPR, now });
      if (decision.action === 'remind') {
        console.log(`#${issue.number}: reminding @${login}`);
        await comment(
          issue.number,
          `${reminderMarker(login)}\n@${login} you claimed this issue on ${day(start)} and no open PR closes it yet. ` +
            `The claim will be released on ${day(decision.releaseAt)} unless a PR with \`Closes #${issue.number}\` is open by then. ` +
            `Comment \`/assign\` to keep it for another ${RELEASE_AFTER_DAYS} days, or \`/unassign\` to release it now.`,
        );
      } else if (decision.action === 'release') {
        console.log(`#${issue.number}: releasing @${login}`);
        await gh(`/repos/${repo()}/issues/${issue.number}/assignees`, { method: 'DELETE', body: { assignees: [login] } });
        await comment(
          issue.number,
          `@${login}'s claim expired with no open PR, so this issue is free again. Comment \`/assign\` to claim it.`,
        );
      }
    }
  }
}

async function checkPR() {
  if (process.env.PR_AUTHOR_TYPE === 'Bot') return;
  const number = Number(process.env.PR_NUMBER);
  const author = process.env.PR_AUTHOR;
  const [owner, name] = repo().split('/');
  const data = await graphql(
    `query($owner: String!, $name: String!, $number: Int!) {
      repository(owner: $owner, name: $name) { pullRequest(number: $number) {
        closingIssuesReferences(first: 20) { nodes { number assignees(first: 10) { nodes { login } } } }
      } }
    }`,
    { owner, name, number },
  );
  const issues = data.repository.pullRequest.closingIssuesReferences.nodes.map((n) => ({
    number: n.number,
    assignees: n.assignees.nodes.map((a) => a.login),
  }));
  const found = conflicts(author, issues);

  const existing = (await ghAll(`/repos/${repo()}/issues/${number}/comments`)).find(
    (c) => c.user?.type === 'Bot' && (c.body ?? '').includes(CONFLICT_MARKER),
  );
  let body;
  if (found.length > 0) {
    const lines = found.map((i) => `- #${i.number} is claimed by ${i.assignees.map((a) => `@${a}`).join(', ')}`);
    body =
      `${CONFLICT_MARKER}\n@${author} this PR closes an issue someone else has claimed:\n\n${lines.join('\n')}\n\n` +
      `Please check with them in the issue before going further, so the work isn't done twice ([how claims work](${contributing()})).`;
  } else if (existing) {
    body = `${CONFLICT_MARKER}\nThis PR no longer closes an issue claimed by someone else.`;
  } else {
    return;
  }
  if (existing) {
    if (existing.body !== body) await gh(`/repos/${repo()}/issues/comments/${existing.id}`, { method: 'PATCH', body: { body } });
  } else {
    await comment(number, body);
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const modes = { command: handleCommand, expire: expireClaims, 'check-pr': checkPR };
  const run = modes[process.argv[2]];
  if (!run) {
    console.error(`usage: issue-claims.mjs <${Object.keys(modes).join('|')}>`);
    process.exit(2);
  }
  await run();
}
