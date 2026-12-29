import { describe, it, expect, vi, beforeEach } from 'vitest';
import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { renderHook } from '@testing-library/react';
import { useSupportLinks } from './use-support-links';

const mockUseVersion = vi.fn();
vi.mock('@/hooks', () => ({ useVersion: () => mockUseVersion() }));

function reportProblemHref() {
  const { result } = renderHook(() => useSupportLinks());
  return result.current.find((link) => link.label === 'Report a problem')?.anchor.href;
}

describe('useSupportLinks', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('fills the running version into the problem issue form', () => {
    mockUseVersion.mockReturnValue({ data: { version: '0.9.0+dev' } });
    expect(reportProblemHref()).toBe(
      'https://github.com/drzero42/nexorious/issues/new?template=problem.yml&version=0.9.0%2Bdev',
    );
  });

  it('still links to the form while the version is unknown', () => {
    mockUseVersion.mockReturnValue({ data: undefined });
    expect(reportProblemHref()).toBe(
      'https://github.com/drzero42/nexorious/issues/new?template=problem.yml',
    );
  });
});

// The Report a problem link names the issue form and one of its fields. GitHub
// ignores a template or field it doesn't know, so a rename would leave the link
// quietly opening the wrong form or dropping the version.
describe('the issue form Report a problem links to', () => {
  const form = path.resolve(__dirname, '../../../../../.github/ISSUE_TEMPLATE/problem.yml');

  it('exists and has a version input', () => {
    expect(existsSync(form)).toBe(true);
    expect(readFileSync(form, 'utf8')).toMatch(/^\s*id: version\s*$/m);
  });
});
