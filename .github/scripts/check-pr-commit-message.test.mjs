import assert from 'node:assert/strict';
import { test } from 'node:test';
import { parser } from '@conventional-commits/parser';
import { commitOverride, missingCommitType, MISSING_TYPE_ERROR, releaseMessage, releaseRelevant, strandedTrailers } from './check-pr-commit-message.mjs';

test('without an override, the message is the title plus PR number, body ignored', () => {
  assert.equal(releaseMessage('fix(deps): update go non-major', 'foo(bar(baz))\n\nlots of notes', '1227'), 'fix(deps): update go non-major (#1227)');
});

test('a BEGIN_COMMIT_OVERRIDE block replaces the message', () => {
  const body = 'BEGIN_COMMIT_OVERRIDE\nfix: x\n\nRelease-As: 1.2.0\nEND_COMMIT_OVERRIDE\n\nfoo(bar(baz))';
  assert.equal(releaseMessage('fix: x', body, '1'), 'fix: x\n\nRelease-As: 1.2.0');
});

// #1208 follow-up: Renovate rendered `{{{prTitle}}}` empty. release-please
// ignores an empty override and falls back to the commit, so must we.
test('an empty override block is ignored', () => {
  const body = 'BEGIN_COMMIT_OVERRIDE\n\nEND_COMMIT_OVERRIDE';
  assert.equal(commitOverride(body), '');
  assert.equal(releaseMessage('fix(deps): update go non-major', body, '1227'), 'fix(deps): update go non-major (#1227)');
  assert.ok(!releaseRelevant('chore(deps): x', body));
});

test('trailers outside an override block are reported as stranded', () => {
  assert.deepEqual(strandedTrailers('Some text\n\nRelease-As: 2.0.0'), ['Release-As: 2.0.0']);
  assert.deepEqual(strandedTrailers('BREAKING CHANGE: drops X'), ['BREAKING CHANGE: drops X']);
  assert.deepEqual(strandedTrailers('mentions BREAKING CHANGE: mid-line only'), []);
  assert.deepEqual(strandedTrailers('BEGIN_COMMIT_OVERRIDE\nfeat: x\n\nRelease-As: 2.0.0\nEND_COMMIT_OVERRIDE'), []);
  assert.deepEqual(
    strandedTrailers('BEGIN_COMMIT_OVERRIDE\nfeat: x\nEND_COMMIT_OVERRIDE\n\nRelease-As: 2.0.0'),
    ['Release-As: 2.0.0'],
  );
});

test('only release-relevant commits are parsed', () => {
  assert.ok(releaseRelevant('fix(deps): update go non-major', ''));
  assert.ok(releaseRelevant('feat: x', ''));
  assert.ok(releaseRelevant('chore!: drop old config', ''));
  assert.ok(releaseRelevant('chore(deps)!: x', ''));
  assert.ok(releaseRelevant('chore: x', 'BEGIN_COMMIT_OVERRIDE\nchore: x\n\nRelease-As: 1.0.0\nEND_COMMIT_OVERRIDE'));
  assert.ok(!releaseRelevant('chore(deps): update anchore/sbom-action action to v0.24.3', 'foo(bar(baz))'));
  assert.ok(!releaseRelevant('ci: x', 'Release-As: 1.0.0'));
});

// #1810: a title with no type was skipped as "not release-relevant", so a fix
// titled in plain prose passed and release-please left it out of the release.
test('a title with no type and no override is missing its commit type', () => {
  assert.ok(missingCommitType('A password over 72 bytes fails with a 500', ''));
  assert.ok(missingCommitType('Update deps', 'BEGIN_COMMIT_OVERRIDE\n\nEND_COMMIT_OVERRIDE'));
  assert.ok(!missingCommitType('chore: x', ''));
  assert.ok(!missingCommitType('chore(deps)!: x', ''));
  assert.ok(!missingCommitType('fxi: misspelled types still count as typed', ''));
  assert.ok(!missingCommitType('a-b: release-please accepts a hyphen in the type', ''));
  assert.ok(!missingCommitType('  fix: leading spaces', ''));
});

test('with an override, the override is judged instead of the title', () => {
  const body = 'BEGIN_COMMIT_OVERRIDE\nfix: x\nEND_COMMIT_OVERRIDE';
  assert.ok(!missingCommitType('A password over 72 bytes fails with a 500', body));
  assert.ok(releaseRelevant('A password over 72 bytes fails with a 500', body));
  assert.equal(releaseMessage('A password over 72 bytes fails with a 500', body, '1804'), 'fix: x');

  const broken = 'BEGIN_COMMIT_OVERRIDE\nnot (a) commit\nEND_COMMIT_OVERRIDE';
  assert.ok(!missingCommitType('A password over 72 bytes fails with a 500', broken));
  assert.throws(() => parser(releaseMessage('A password over 72 bytes fails with a 500', broken, '1804')));
});

test('the missing-type error says in one sentence how to fix the title and that the maintainer can edit it', () => {
  const error = MISSING_TYPE_ERROR;
  assert.ok(error.startsWith('::error::'), error);
  const text = error.slice('::error::'.length);
  assert.equal(text.match(/[.!?](\s|$)/g)?.length, 1, `not one sentence: ${text}`);
  assert.match(text, /`fix: /);
  assert.match(text, /maintainer can edit/);
  assert.doesNotMatch(text, /release-please/);
});
