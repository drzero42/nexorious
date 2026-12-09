import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent } from '@/test/test-utils';
import { Command, CommandInput, CommandItem, CommandList } from './command';

function renderCommand(onKeyDown?: React.KeyboardEventHandler<HTMLInputElement>) {
  render(
    <Command>
      <CommandInput placeholder="Search" onKeyDown={onKeyDown} />
      <CommandList>
        <CommandItem value="first">First</CommandItem>
        <CommandItem value="second">Second</CommandItem>
        <CommandItem value="third">Third</CommandItem>
      </CommandList>
    </Command>,
  );
  return screen.getByPlaceholderText('Search');
}

function selectedItem() {
  return document.querySelector('[cmdk-item][data-selected="true"]')?.textContent;
}

// cmdk takes Home and End to jump to the first or last item and prevents
// their default, so the input's caret never moved (#1720).
describe('CommandInput', () => {
  it.each([
    ['Home', false],
    ['End', false],
    ['Home', true],
    ['End', true],
  ])('leaves %s (shift: %s) to the input', (key, shiftKey) => {
    const input = renderCommand();
    fireEvent.keyDown(input, { key: 'ArrowDown' });
    expect(selectedItem()).toBe('Second');

    const notPrevented = fireEvent.keyDown(input, { key, shiftKey });

    expect(notPrevented).toBe(true);
    expect(selectedItem()).toBe('Second');
  });

  it('still moves the selection with the arrow keys', () => {
    const input = renderCommand();
    expect(selectedItem()).toBe('First');

    fireEvent.keyDown(input, { key: 'ArrowDown' });
    fireEvent.keyDown(input, { key: 'ArrowDown' });

    expect(selectedItem()).toBe('Third');
  });

  it("calls the caller's onKeyDown for Home and End", () => {
    const onKeyDown = vi.fn();
    const input = renderCommand(onKeyDown);

    fireEvent.keyDown(input, { key: 'Home' });
    fireEvent.keyDown(input, { key: 'End' });

    expect(onKeyDown).toHaveBeenCalledTimes(2);
  });
});
