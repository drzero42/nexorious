/**
 * A gate for an msw handler: the handler awaits `released`, and the test calls
 * `release()` once it has done what must happen while the request is in flight.
 */
export function heldResponse(): { released: Promise<void>; release: () => void } {
  let release!: () => void;
  const released = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { released, release };
}
