import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, it, expect, vi } from 'vitest';
import { NavLink } from './nav-link';
import { Library } from 'lucide-react';

describe('NavLink', () => {
  const defaultProps = {
    href: '/games',
    label: 'Library',
    icon: <Library className="h-4 w-4" data-testid="icon" />,
    activeHref: undefined,
  };

  it('shows badge when count > 0', () => {
    render(<NavLink {...defaultProps} badge={5} />);
    expect(screen.getByText('5')).toBeInTheDocument();
  });

  it('hides badge when count is 0', () => {
    render(<NavLink {...defaultProps} badge={0} />);
    expect(screen.queryByText('0')).not.toBeInTheDocument();
  });

  it('is the current page only when it is the active item', () => {
    const { rerender } = render(<NavLink {...defaultProps} activeHref="/games" />);
    const link = screen.getByRole('link');
    expect(link).toHaveAttribute('aria-current', 'page');
    expect(link).toHaveClass('bg-sidebar-accent');

    rerender(<NavLink {...defaultProps} activeHref="/wishlist" />);
    expect(screen.getByRole('link')).not.toHaveAttribute('aria-current');
  });

  it('calls onNavigate when clicked', async () => {
    const user = userEvent.setup();
    const onNavigate = vi.fn();
    render(<NavLink {...defaultProps} onNavigate={onNavigate} />);

    await user.click(screen.getByRole('link'));
    expect(onNavigate).toHaveBeenCalled();
  });
});
