import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  NOTICE_DAYS,
  PR_NOTE_MARKER,
  RELEASE_AFTER_DAYS,
  REMIND_AFTER_DAYS,
  claimDecision,
  claimStart,
  partOfLinksOfOpenPRs,
  conflicts,
  parseCommand,
  partOfLinks,
  prCommentBody,
  prNotes,
  reminderSince,
  sameLogin,
} from './issue-claims.mjs';

const DAY = 24 * 60 * 60 * 1000;
const t0 = new Date('2026-12-01T10:00:00Z');
const at = (days) => new Date(t0.getTime() + days * DAY);

test('a command is the exact first non-blank line, with at most one @user', () => {
  assert.deepEqual(parseCommand('/assign'), { action: 'assign', user: null });
  assert.deepEqual(parseCommand('\n  /unassign  \r\nthanks'), { action: 'unassign', user: null });
  assert.deepEqual(parseCommand('/assign @Some-User'), { action: 'assign', user: 'Some-User' });
  assert.deepEqual(parseCommand('/unassign   @x'), { action: 'unassign', user: 'x' });
  assert.equal(parseCommand('I could /assign myself'), null);
  assert.equal(parseCommand('/assign me please'), null);
  assert.equal(parseCommand('/assign @a @b'), null);
  assert.equal(parseCommand('/assign @-bad'), null);
  assert.equal(parseCommand('/assign@x'), null);
  assert.equal(parseCommand('/assigned'), null);
  assert.equal(parseCommand(''), null);
  assert.equal(parseCommand(undefined), null);
});

test('logins compare case-insensitively', () => {
  assert.ok(sameLogin('DrZero42', 'drzero42'));
  assert.ok(!sameLogin('a', 'b'));
});

test('a claim starts at the latest assignment or renewing /assign of that user', () => {
  const events = [
    { event: 'assigned', assignee: { login: 'a' }, created_at: at(0).toISOString() },
    { event: 'assigned', assignee: { login: 'b' }, created_at: at(5).toISOString() },
    { event: 'labeled', created_at: at(6).toISOString() },
  ];
  const comments = [
    { user: { login: 'a' }, body: '/assign', created_at: at(3).toISOString() },
    { user: { login: 'b' }, body: 'nice, /assign worked', created_at: at(9).toISOString() },
    // A maintainer assigning someone else doesn't renew the maintainer's own claim.
    { user: { login: 'a' }, body: '/assign @b', created_at: at(10).toISOString() },
    { user: { login: 'a' }, body: '/assign @A', created_at: at(4).toISOString() },
  ];
  assert.deepEqual(claimStart(events, comments, 'a'), at(4));
  assert.deepEqual(claimStart(events, comments, 'b'), at(5));
  assert.equal(claimStart(events, comments, 'c'), null);
});

test('only a bot reminder for that user after the claim started counts', () => {
  const marker = (l) => `<!-- issue-claim-reminder @${l} -->\nhello`;
  const comments = [
    { user: { type: 'Bot' }, body: marker('a'), created_at: at(1).toISOString() },
    { user: { type: 'Bot' }, body: marker('a'), created_at: at(8).toISOString() },
    { user: { type: 'Bot' }, body: marker('b'), created_at: at(9).toISOString() },
    { user: { type: 'User' }, body: marker('a'), created_at: at(10).toISOString() },
  ];
  assert.deepEqual(reminderSince(comments, 'a', at(0)), at(8));
  assert.equal(reminderSince(comments, 'a', at(8)), null);
  assert.deepEqual(reminderSince(comments, 'b', at(0)), at(9));
});

test('an open PR keeps a claim of any age', () => {
  assert.deepEqual(claimDecision({ start: t0, reminder: null, hasOpenPR: true, now: at(100) }), { action: 'keep' });
});

test('a claim is reminded after REMIND_AFTER_DAYS and released at RELEASE_AFTER_DAYS', () => {
  assert.equal(claimDecision({ start: t0, reminder: null, hasOpenPR: false, now: at(REMIND_AFTER_DAYS - 0.1) }).action, 'keep');
  const remind = claimDecision({ start: t0, reminder: null, hasOpenPR: false, now: at(REMIND_AFTER_DAYS) });
  assert.equal(remind.action, 'remind');
  assert.deepEqual(remind.releaseAt, at(RELEASE_AFTER_DAYS));

  const reminder = at(REMIND_AFTER_DAYS);
  assert.equal(claimDecision({ start: t0, reminder, hasOpenPR: false, now: at(RELEASE_AFTER_DAYS - 0.1) }).action, 'keep');
  assert.equal(claimDecision({ start: t0, reminder, hasOpenPR: false, now: at(RELEASE_AFTER_DAYS) }).action, 'release');
});

// A PR that closed (unmerged) late in a claim leaves it old with no reminder:
// the holder still gets NOTICE_DAYS of warning before losing it.
test('an old claim without a reminder still gets the full notice', () => {
  const now = at(30);
  const remind = claimDecision({ start: t0, reminder: null, hasOpenPR: false, now });
  assert.equal(remind.action, 'remind');
  assert.deepEqual(remind.releaseAt, at(30 + NOTICE_DAYS));
  assert.equal(claimDecision({ start: t0, reminder: now, hasOpenPR: false, now: at(30 + NOTICE_DAYS - 0.1) }).action, 'keep');
  assert.equal(claimDecision({ start: t0, reminder: now, hasOpenPR: false, now: at(30 + NOTICE_DAYS) }).action, 'release');
});

test('a PR conflicts only with issues claimed by someone other than its author', () => {
  const issues = [
    { number: 1, assignees: [] },
    { number: 2, assignees: ['author'] },
    { number: 3, assignees: ['other'] },
    { number: 4, assignees: ['author', 'other'] },
  ];
  assert.deepEqual(
    conflicts('author', issues).map((i) => i.number),
    [3],
  );
});

test('Part of links are case-insensitive, one keyword per issue, same-repo only', () => {
  assert.deepEqual(partOfLinks('Part of #12'), [12]);
  assert.deepEqual(partOfLinks('Part  of\t#3'), [3]);
  assert.deepEqual(partOfLinks('Some work.\n\nPART OF #7 and part of: #8'), [7, 8]);
  assert.deepEqual(partOfLinks('Part of #12, part of #13'), [12, 13]);
  assert.deepEqual(partOfLinks('Part of #12, #13'), [12]);
  assert.deepEqual(partOfLinks('Part of #12. Also part of #12'), [12]);
  assert.deepEqual(partOfLinks('Part of other/repo#5, part of drzero42/nexorious#6'), []);
  assert.deepEqual(partOfLinks('the counterpart of #9, part of #10x, partof #11'), []);
  assert.deepEqual(partOfLinks(null), []);
});

const issue = (number, { state = 'open', type = null, labels = [], assignees = [] } = {}) => ({
  number,
  state,
  type,
  labels,
  assignees,
});

test('a PR gets a note for each linked issue that is unclaimed, untriaged or claimed by someone else', () => {
  const notes = prNotes({
    author: 'Author',
    authorCanWrite: false,
    issues: [
      issue(1, { labels: ['needs-triage'] }),
      issue(2, { type: 'Bug', labels: ['needs-info'], assignees: ['author'] }),
      issue(3, { type: 'Bug' }),
      issue(4, { labels: ['ready-for-agent'] }),
      issue(5, { labels: ['help wanted'], assignees: ['other'] }),
      issue(6, { labels: ['ready-for-human'], assignees: ['author'] }),
      issue(7, { state: 'closed', labels: ['needs-triage'], assignees: ['other'] }),
      issue(8, { type: 'Epic' }),
      issue(9, { type: 'Epic', labels: ['needs-triage'], assignees: ['other'] }),
    ],
  });
  assert.deepEqual(notes.claimed.map((i) => i.number), [5, 9]);
  assert.deepEqual(notes.unclaimed.map((i) => i.number), [1, 3, 4]);
  assert.deepEqual(notes.untriaged.map((i) => i.number), [1, 2, 3]);
});

test('an author with write access only gets the claimed-by-someone-else note', () => {
  const notes = prNotes({
    author: 'maint',
    authorCanWrite: true,
    issues: [issue(1, { labels: ['needs-triage'] }), issue(2, { labels: ['ready-for-agent'] }), issue(3, { assignees: ['other'] })],
  });
  assert.deepEqual(notes.claimed.map((i) => i.number), [3]);
  assert.deepEqual(notes.unclaimed, []);
  assert.deepEqual(notes.untriaged, []);
});

const MARKER = PR_NOTE_MARKER;
const none = { claimed: [], unclaimed: [], untriaged: [] };
const REPO = 'https://github.com/o/r';
const comment = (notes) => prCommentBody({ author: 'alice', notes: { ...none, ...notes }, hasExisting: false, link: 'https://example.test/claims', repoUrl: REPO });
const ASSIGN_STEP = /comment `\/assign`, just that word, on/;
const PLAN_MAY_SHIFT = /plan may still shift/;

test('an unclaimed ready issue gets the /assign step with a link to the issue', () => {
  const body = comment({ unclaimed: [issue(13, { labels: ['ready-for-agent'] })] });
  assert.ok(body.startsWith(`${MARKER}\n@alice`));
  assert.match(body, ASSIGN_STEP);
  assert.match(body, /\[#13\]\(https:\/\/github\.com\/o\/r\/issues\/13\)/);
  assert.match(body, /not this PR/);
  assert.match(body, /nobody starts the same work/);
  assert.doesNotMatch(body, PLAN_MAY_SHIFT);
  assert.match(body, /https:\/\/example\.test\/claims/);
});

test('an unclaimed untriaged issue gets the /assign step and the plan-may-shift line', () => {
  const body = comment({ unclaimed: [issue(12), issue(14)], untriaged: [issue(12)] });
  assert.match(body, ASSIGN_STEP);
  assert.match(body, /\[#12\]\(https:\/\/github\.com\/o\/r\/issues\/12\)/);
  assert.match(body, /\[#14\]\(https:\/\/github\.com\/o\/r\/issues\/14\)/);
  assert.match(body, PLAN_MAY_SHIFT);
  assert.match(body, /maintainer will say so on this PR/);
  assert.doesNotMatch(body, /wait/i);
});

test('an untriaged issue the author already claimed gets only the plan-may-shift line', () => {
  const body = comment({ untriaged: [issue(12, { assignees: ['alice'] })] });
  assert.match(body, PLAN_MAY_SHIFT);
  assert.match(body, /#12/);
  assert.doesNotMatch(body, /\/assign/);
});

test('an issue claimed by someone else gets the claimed-by-someone-else warning', () => {
  const body = comment({ claimed: [issue(5, { assignees: ['bob', 'carol'] })] });
  assert.equal(
    body,
    `${MARKER}\n@alice thanks for the PR! A few notes about the issues it links:\n\n` +
      `**Claimed by someone else.** This PR links an issue someone else has claimed:\n\n` +
      `- #5 is claimed by @bob, @carol\n\n` +
      `Please check with them in the issue before going further, so the work isn't done twice.\n\n` +
      `([how claims work](https://example.test/claims))`,
  );
});

test('the note has no bold Not ready yet / Not claimed headings', () => {
  const body = comment({ claimed: [issue(5, { assignees: ['bob'] })], unclaimed: [issue(12)], untriaged: [issue(12), issue(13)] });
  assert.doesNotMatch(body, /Not ready yet|Not claimed/);
});

test('with nothing to flag, an existing comment becomes one neutral line and no new one is posted', () => {
  assert.equal(prCommentBody({ author: 'alice', notes: none, hasExisting: false, link: 'x', repoUrl: REPO }), null);
  const neutral = prCommentBody({ author: 'alice', notes: none, hasExisting: true, link: 'x', repoUrl: REPO });
  assert.ok(neutral.startsWith(`${MARKER}\n`));
  assert.equal(neutral.split('\n').length, 2);
});

test('the expiry keeps a claim on an issue an open PR links with Part of', () => {
  const linked = partOfLinksOfOpenPRs([
    { number: 100, draft: false, body: 'Part of #12' },
    { number: 101, draft: true, body: 'part of #13, #14' },
    { number: 102, draft: false, body: null },
    { number: 103, draft: false, body: 'Closes #15' },
  ]);
  assert.deepEqual([...linked].sort((a, b) => a - b), [12, 13]);
  assert.equal(claimDecision({ start: t0, reminder: at(7), hasOpenPR: linked.has(12), now: at(100) }).action, 'keep');
});
