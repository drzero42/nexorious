import { describe, it, expect } from 'vitest';
import { render, screen } from '@/test/test-utils';
import { PlayStatus } from '@/types';
import { StatusProgress } from './status-progress';
import { statusTokens } from '@/lib/play-status';
import { statusIcons } from './status-progress-data';

describe('StatusProgress', () => {
  it('renders the status label and count', () => {
    render(<StatusProgress status={PlayStatus.IN_PROGRESS} count={5} total={20} />);

    expect(screen.getByText('In Progress')).toBeInTheDocument();
    expect(screen.getByText('(5 games)')).toBeInTheDocument();
  });

  it('renders singular "game" when count is 1', () => {
    render(<StatusProgress status={PlayStatus.COMPLETED} count={1} total={10} />);

    expect(screen.getByText('(1 game)')).toBeInTheDocument();
  });

  it('displays correct percentage', () => {
    render(<StatusProgress status={PlayStatus.COMPLETED} count={25} total={100} />);

    expect(screen.getByText('25.0%')).toBeInTheDocument();
  });

  it('displays 0% when total is 0', () => {
    render(<StatusProgress status={PlayStatus.NOT_STARTED} count={0} total={0} />);

    expect(screen.getByText('0.0%')).toBeInTheDocument();
  });

  it('renders the status icon as decoration beside the label', () => {
    const { container } = render(
      <StatusProgress status={PlayStatus.MASTERED} count={3} total={10} />,
    );

    expect(container.querySelector('svg[aria-hidden="true"]')).toBeInTheDocument();
    expect(screen.getByText('Mastered')).toBeInTheDocument();
  });

  it('shows description when showDescription is true', () => {
    render(<StatusProgress status={PlayStatus.SHELVED} count={2} total={10} showDescription />);

    expect(screen.getByText('On hold for later')).toBeInTheDocument();
  });

  it('does not show description by default', () => {
    render(<StatusProgress status={PlayStatus.SHELVED} count={2} total={10} />);

    expect(screen.queryByText('On hold for later')).not.toBeInTheDocument();
  });

  it('applies custom className', () => {
    const { container } = render(
      <StatusProgress status={PlayStatus.DROPPED} count={1} total={10} className="custom-class" />,
    );

    expect(container.firstChild).toHaveClass('custom-class');
  });
});

describe('status exports', () => {
  // Each lookup map must be populated for every PlayStatus (missing-key invariant),
  // with a per-map shape check that mirrors the original assertions.
  it.each([
    ['tokens', statusTokens, (v: unknown) => expect(v).toMatch(/^status-/)],
    ['icons', statusIcons, (v: unknown) => expect(v).toBeDefined()],
  ] as const)('has %s for all play statuses', (_name, map, check) => {
    Object.values(PlayStatus).forEach((status) => {
      expect(map[status]).toBeDefined();
      check(map[status]);
    });
  });
});
