import { describe, it, expect } from 'vitest';
import { formatRelativeTime, isJobInProgress, JobStatus } from './jobs';
import type { Job } from './jobs';

function makeJob(status: JobStatus, isTerminal: boolean): Job {
  return { status, isTerminal } as Job;
}

describe('isJobInProgress', () => {
  // isJobInProgress is `!job.isTerminal` — the status is not inspected, so the
  // only meaningful axis is the isTerminal flag.
  it.each([
    [false, true],
    [true, false],
  ])('isTerminal=%s → %s', (isTerminal, expected) => {
    expect(isJobInProgress(makeJob(JobStatus.PROCESSING, isTerminal))).toBe(expected);
  });
});

describe('formatRelativeTime', () => {
  const minutesAgo = (m: number) => new Date(Date.now() - m * 60_000).toISOString();

  it('writes the time in the language it is given', () => {
    expect(formatRelativeTime(minutesAgo(5), '-', 'auto', 'es')).toBe('hace 5 min');
  });

  it('keeps the English short form, with "1d ago" rather than "yesterday"', () => {
    expect(formatRelativeTime(minutesAgo(5), '-', 'auto', 'en')).toBe('5m ago');
    expect(formatRelativeTime(minutesAgo(3 * 60), '-', 'auto', 'en')).toBe('3h ago');
    expect(formatRelativeTime(minutesAgo(25 * 60), '-', 'auto', 'en')).toBe('1d ago');
  });
});
