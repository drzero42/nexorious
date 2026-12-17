// Issue claims: who is working on which issue (CONTRIBUTING.md).
//
// An issue is taken when it has an assignee or an open PR linked to it: one
// that closes it (a closing keyword) or says `Part of #N` (partOfLinks).
// Contributors without write access can't assign themselves, so a comment of
// `/assign` claims a free issue and `/unassign` releases it; someone with write
// access can act for another user with `/assign @user` / `/unassign @user`
// (GitHub only assigns a user who has commented or has write access). A claim with no
// open linked PR gets a reminder after REMIND_AFTER_DAYS and is released once it is
// RELEASE_AFTER_DAYS old and the reminder has stood for NOTICE_DAYS. The
// holder commenting `/assign` again restarts the clock. Maintainers are held
// to the same rules; issues of the Epic type are exempt, since no single PR closes one.
// The bot never assigns a PR's author: GitHub only assigns someone who has
// commented on the issue, so `/assign` stays the way to claim.
//
// Modes (first argument):
//   command   handle an /assign or /unassign issue comment
//   expire    remind and release stale claims (daily)
//   check-pr  note on a PR the linked issues that are claimed by someone
//             else, unclaimed, or not triaged yet (prNotes)
//
// The decisions are pure functions, exported for the tests; the rest talks to
// the GitHub API with the workflow's token. Untrusted text (comment bodies)
// arrives only through the environment, and PR descriptions are only parsed.

import { pathToFileURL } from 'node:url';

const DAY = 24 * 60 * 60 * 1000;
export const REMIND_AFTER_DAYS = 7;
export const RELEASE_AFTER_DAYS = 14;
export const NOTICE_DAYS = 7;
const EXEMPT_TYPES = ['Epic'];

const reminderMarker = (login) => `<!-- issue-claim-reminder @${login} -->`;
// Finds the bot's one comment on a PR. It predates the notes beyond the
// conflict warning; the text stays so existing comments are still found.
export const PR_NOTE_MARKER = '<!-- issue-claim-conflict -->';

// The command in a comment: its first non-blank line must be exactly
// `/assign` or `/unassign`, optionally followed by one `@user` (for a
// maintainer acting for someone else), so prose that mentions a command
// doesn't count. Returns { action, user } with user null for oneself.
export function parseCommand(body) {
  const first = (body ?? '').split(/\r?\n/).find((l) => l.trim() !== '');
  const m = first?.trim().match(/^\/(assign|unassign)(?:\s+@([A-Za-z0-9](?:[A-Za-z0-9-]{0,38})))?$/);
  return m ? { action: m[1], user: m[2] ?? null } : null;
}

// GitHub logins are case-insensitive.
export const sameLogin = (a, b) => a.toLowerCase() === b.toLowerCase();

// A bare `/assign`, or one naming the commenter.
const isSelfAssign = (cmd, login) => cmd?.action === 'assign' && (!cmd.user || sameLogin(cmd.user, login));

// When login's current claim started: their latest assignment, or their latest
// `/assign` comment if that is later (a renewal). A maintainer's `/assign @user`
// counts through the assignment it makes.
export function claimStart(events, comments, login) {
  const times = [
    ...events
      .filter((e) => e.event === 'assigned' && e.assignee?.login === login)
      .map((e) => e.created_at),
    ...comments
      .filter((c) => c.user?.login === login && isSelfAssign(parseCommand(c.body), login))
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

// The issues a PR links that are claimed by someone other than its author.
export function conflicts(prAuthor, issues) {
  return issues.filter((i) => i.assignees.length > 0 && !i.assignees.some((a) => sameLogin(a, prAuthor)));
}

// The labels that mark an issue as triaged and ready to be worked on.
const READY_LABELS = ['ready-for-agent', 'ready-for-human', 'help wanted'];

// The notes a PR gets about the open issues it links, each a list of issues
// ({ number, state, type, labels, assignees }, the issue type's name or null,
// labels and assignees as names):
//   claimed    claimed by someone other than the author (every author)
//   unclaimed  nobody has claimed it, ready or not
//   untriaged  not labelled ready, so its plan may still shift in triage,
//              whoever has claimed it
// unclaimed and untriaged skip authors with write access and exempt issues.
export function prNotes({ author, authorCanWrite, issues }) {
  const open = issues.filter((i) => i.state === 'open');
  const nudged = authorCanWrite ? [] : open.filter((i) => !EXEMPT_TYPES.includes(i.type));
  const ready = (i) => i.labels.some((l) => READY_LABELS.includes(l));
  return {
    claimed: conflicts(author, open),
    unclaimed: nudged.filter((i) => i.assignees.length === 0),
    untriaged: nudged.filter((i) => !ready(i)),
  };
}

// The bot's one comment on a PR for the notes it gets. An issue claimed by
// someone else gets a warning section; the unclaimed and untriaged notes are
// friendly paragraphs under the same greeting: a `/assign` step linking each
// unclaimed issue, and a line that an untriaged issue's plan may still shift. With nothing to
// flag it is one neutral line when a comment exists to rewrite, and null (post
// nothing) otherwise. link points at CONTRIBUTING.md's claiming rules, repoUrl
// at the repository the issues are in.
export function prCommentBody({ author, notes, hasExisting, link, repoUrl }) {
  const list = (issues, line) => issues.map((i) => `- ${line(i)}`).join('\n');
  const refs = (issues) => {
    const names = issues.map((i) => `#${i.number}`);
    return names.length > 1 ? `${names.slice(0, -1).join(', ')} and ${names.at(-1)}` : names[0];
  };
  const sections = [];
  if (notes.claimed.length > 0) {
    sections.push(
      `**Claimed by someone else.** This PR links an issue someone else has claimed:\n\n` +
        `${list(notes.claimed, (i) => `#${i.number} is claimed by ${i.assignees.map((a) => `@${a}`).join(', ')}`)}\n\n` +
        `Please check with them in the issue before going further, so the work isn't done twice.`,
    );
  }
  if (notes.unclaimed.length > 0) {
    const one = notes.unclaimed.length === 1;
    const issueLink = (i) => `[#${i.number}](${repoUrl}/issues/${i.number})`;
    sections.push(
      (one
        ? `One small step: comment \`/assign\`, just that word, on ${issueLink(notes.unclaimed[0])} (on the issue, not this PR).`
        : `One small step: comment \`/assign\`, just that word, on each of these issues (on the issue, not this PR):\n\n` +
          list(notes.unclaimed, issueLink)) +
        `\n\nThat claims ${one ? 'it' : 'them'} for you, so others can see you're on ${one ? 'it' : 'them'} and nobody starts the same work.`,
    );
  }
  if (notes.untriaged.length > 0) {
    const one = notes.untriaged.length === 1;
    sections.push(
      `${refs(notes.untriaged)} ${one ? "hasn't" : "haven't"} been triaged yet, so the plan may still shift. ` +
        `If it does, the maintainer will say so on this PR.`,
    );
  }
  if (sections.length === 0) {
    return hasExisting ? `${PR_NOTE_MARKER}\nThere's nothing to flag about this PR's linked issues any more.` : null;
  }
  return (
    `${PR_NOTE_MARKER}\n@${author} thanks for the PR! A few notes about the issues it links:\n\n` +
    `${sections.join('\n\n')}\n\n([how claims work](${link}))`
  );
}

// The issues a PR description links with `Part of #N`, matched the way GitHub
// matches closing keywords: case-insensitive, anywhere in the text, an
// optional colon, one keyword per issue (`Part of #12, #13` links only #12),
// and only a same-repo `#N` (an `owner/repo#N` reference is ignored).
export function partOfLinks(body) {
  const found = [...(body ?? '').matchAll(/\bpart\s+of:?\s+#(\d+)(?![\w/])/gi)].map((m) => Number(m[1]));
  return [...new Set(found)];
}

// The issues the given open PRs (drafts included) link with `Part of #N`.
// GitHub's closing references can't see these links, so the expiry reads them
// from the PR descriptions.
export function partOfLinksOfOpenPRs(prs) {
  return new Set(prs.flatMap((p) => partOfLinks(p.body)));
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

async function hasOpenPRClosing(number) {
  const [owner, name] = repo().split('/');
  const data = await graphql(
    `query($owner: String!, $name: String!, $number: Int!) {
      repository(owner: $owner, name: $name) { issue(number: $number) {
        closedByPullRequestsReferences(first: 20, includeClosedPrs: false) { nodes { number state } }
      } }
    }`,
    { owner, name, number },
  );
  return data.repository.issue.closedByPullRequestsReferences.nodes.some((p) => p.state === 'OPEN');
}

// --- modes ---

// Whether login may act for others: write access or more. The REST
// `permission` field folds maintain into write and triage into read.
async function canWrite(login) {
  const { data } = await gh(`/repos/${repo()}/collaborators/${login}/permission`);
  return ['admin', 'write'].includes(data.permission);
}

async function handleCommand() {
  const number = Number(process.env.ISSUE_NUMBER);
  const author = process.env.COMMENT_AUTHOR;
  if (process.env.COMMENT_AUTHOR_TYPE === 'Bot') return;
  const parsed = parseCommand(process.env.COMMENT_BODY);
  if (!parsed) return;

  // `/assign @user` names someone else; only write access may do that.
  const user = parsed.user ?? author;
  const self = sameLogin(user, author);
  if (!self && !(await canWrite(author))) {
    await comment(
      number,
      `@${author} only maintainers can assign or release someone else. Comment \`/${parsed.action}\` on its own to act for yourself.`,
    );
    return;
  }

  const { data: issue } = await gh(`/repos/${repo()}/issues/${number}`);
  const holders = issue.assignees.map((a) => a.login);
  const holder = holders.find((h) => sameLogin(h, user));

  if (parsed.action === 'unassign') {
    if (!holder) {
      await comment(number, `@${author} ${self ? "you aren't" : `@${user} isn't`} assigned to this issue, so there was nothing to release.`);
      return;
    }
    await gh(`/repos/${repo()}/issues/${number}/assignees`, { method: 'DELETE', body: { assignees: [holder] } });
    await comment(
      number,
      `${self ? `@${author} released` : `@${author} released @${holder}'s claim on`} this issue; it is free for anyone to claim with \`/assign\`.`,
    );
    return;
  }

  if (issue.state !== 'open') {
    await comment(number, `@${author} this issue is closed, so it can't be claimed.`);
    return;
  }
  if (holder && self) {
    await comment(
      number,
      `@${author} this issue is already yours. Your claim now runs ${RELEASE_AFTER_DAYS} days from today, or for as long as an open PR with \`Closes #${number}\` or \`Part of #${number}\` is open.`,
    );
    return;
  }
  if (holder) {
    await comment(number, `@${author} this issue is already assigned to @${holder}.`);
    return;
  }
  if (holders.length > 0) {
    const list = holders.map((h) => `@${h}`).join(', ');
    await comment(
      number,
      self
        ? `@${author} this issue is already claimed by ${list}. Ask them here before starting on it, or pick a free issue ([how claims work](${contributing()})).`
        : `@${author} this issue is already claimed by ${list}. Release that claim first with \`/unassign @<user>\`.`,
    );
    return;
  }

  // GitHub drops a user it can't assign, or rejects the request (e.g. no such user).
  const updated = await gh(`/repos/${repo()}/issues/${number}/assignees`, {
    method: 'POST',
    body: { assignees: [user] },
  }).then(
    (r) => r.data,
    (e) => (console.error(e.message), null),
  );
  if (!updated?.assignees.some((a) => sameLogin(a.login, user))) {
    await comment(
      number,
      self
        ? `@${author} GitHub wouldn't assign this issue to you. A maintainer will assign it by hand.`
        : `@${author} GitHub wouldn't assign this issue to @${user}: they need to have commented on it, or have write access.`,
    );
    return;
  }
  await comment(
    number,
    `@${user} this issue is ${self ? 'yours' : `now yours (assigned by @${author})`}. Open a PR with \`Closes #${number}\` ` +
      `(or \`Part of #${number}\` if it moves the issue forward without finishing it) when it's ready: ` +
      `an open PR keeps the claim, and without one it is released after ${RELEASE_AFTER_DAYS} days ` +
      `(with a reminder first). Comment \`/assign\` to renew it, or \`/unassign\` if you stop working on it.`,
  );
}

async function expireClaims() {
  const now = new Date();
  const issues = (await ghAll(`/repos/${repo()}/issues?state=open&assignee=*`)).filter(
    (i) => !i.pull_request && !EXEMPT_TYPES.includes(i.type?.name),
  );
  const partOf = partOfLinksOfOpenPRs(await ghAll(`/repos/${repo()}/pulls?state=open`));
  for (const issue of issues) {
    const holders = issue.assignees.filter((a) => a.type !== 'Bot').map((a) => a.login);
    if (holders.length === 0) continue;
    const hasOpenPR = partOf.has(issue.number) || (await hasOpenPRClosing(issue.number));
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
          `${reminderMarker(login)}\n@${login} you claimed this issue on ${day(start)} and no open PR is linked to it yet. ` +
            `The claim will be released on ${day(decision.releaseAt)} unless a PR with \`Closes #${issue.number}\` ` +
            `or \`Part of #${issue.number}\` is open by then. ` +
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
        body
        closingIssuesReferences(first: 20) { nodes { number repository { nameWithOwner } } }
      } }
    }`,
    { owner, name, number },
  );
  const pr = data.repository.pullRequest;
  const closing = pr.closingIssuesReferences.nodes
    .filter((n) => n.repository.nameWithOwner.toLowerCase() === repo().toLowerCase())
    .map((n) => n.number);
  const linked = [...new Set([...closing, ...partOfLinks(pr.body)])];

  const issues = [];
  for (const n of linked) {
    // A `Part of` number may be a PR, or no issue at all.
    const res = await gh(`/repos/${repo()}/issues/${n}`).then(
      (r) => r.data,
      (e) => (console.error(e.message), null),
    );
    if (!res || res.pull_request) continue;
    issues.push({
      number: n,
      state: res.state,
      type: res.type?.name ?? null,
      labels: res.labels.map((l) => l.name),
      assignees: res.assignees.map((a) => a.login),
    });
  }
  // A failed lookup counts as no write access: the author then gets the notes.
  const authorCanWrite =
    issues.length > 0 &&
    (await canWrite(author).catch((e) => (console.error(e.message), false)));
  const notes = prNotes({ author, authorCanWrite, issues });

  const existing = (await ghAll(`/repos/${repo()}/issues/${number}/comments`)).find(
    (c) => c.user?.type === 'Bot' && (c.body ?? '').includes(PR_NOTE_MARKER),
  );
  const body = prCommentBody({
    author,
    notes,
    hasExisting: Boolean(existing),
    link: contributing(),
    repoUrl: `https://github.com/${repo()}`,
  });
  if (!body) return;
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
