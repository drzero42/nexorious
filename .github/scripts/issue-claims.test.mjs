import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  NOTICE_DAYS,
  RELEASE_AFTER_DAYS,
  REMIND_AFTER_DAYS,
  claimDecision,
  claimStart,
  conflicts,
  parseCommand,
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
