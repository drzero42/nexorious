import { useState } from 'react';
import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Input } from './input';

function ControlledSearch() {
  const [value, setValue] = useState('');
  return (
    <>
      <Input
        type="search"
        aria-label="Search"
        clearable
        value={value}
        onChange={(e) => setValue(e.target.value)}
      />
      <output>{`value=${value}`}</output>
    </>
  );
}

describe('Input', () => {
  describe('clearable', () => {
    it('shows the clear button only while the box has text', async () => {
      const user = userEvent.setup();
      render(<ControlledSearch />);
      expect(screen.queryByRole('button', { name: 'Clear search' })).not.toBeInTheDocument();

      await user.type(screen.getByRole('searchbox', { name: 'Search' }), 'zelda');

      expect(screen.getByRole('button', { name: 'Clear search' })).toBeInTheDocument();
    });

    it('empties the box through its onChange and puts focus back in it', async () => {
      const user = userEvent.setup();
      render(<ControlledSearch />);
      const box = screen.getByRole('searchbox', { name: 'Search' });
      await user.type(box, 'zelda');

      await user.click(screen.getByRole('button', { name: 'Clear search' }));

      expect(box).toHaveValue('');
      expect(screen.getByText('value=')).toBeInTheDocument();
      expect(box).toHaveFocus();
      expect(screen.queryByRole('button', { name: 'Clear search' })).not.toBeInTheDocument();
    });

    it('clears an uncontrolled box too', async () => {
      const user = userEvent.setup();
      render(<Input type="search" aria-label="Search" clearable defaultValue="mario" />);

      await user.click(screen.getByRole('button', { name: 'Clear search' }));

      expect(screen.getByRole('searchbox', { name: 'Search' })).toHaveValue('');
      expect(screen.queryByRole('button', { name: 'Clear search' })).not.toBeInTheDocument();
    });
  });

  it('without clearable, renders a bare input with no clear button', () => {
    const { container } = render(<Input aria-label="Name" defaultValue="mario" />);

    expect(container.firstElementChild?.tagName).toBe('INPUT');
    expect(screen.queryByRole('button')).not.toBeInTheDocument();
  });
});
