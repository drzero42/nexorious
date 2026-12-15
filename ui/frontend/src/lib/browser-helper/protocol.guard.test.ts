import { readFileSync } from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { describe, it, expect } from 'vitest';
import {
  HANDOFF_ERRORS,
  HANDOFF_PROTOCOL,
  HELPER_MESSAGE_TYPES,
  PAGE_MESSAGE_TYPES,
} from './protocol';

// The helper's protocol.js is a plain browser script that defines globals, so
// it is run here, as the extension's own tests do, and its values read back.
const source = readFileSync(
  path.resolve(__dirname, '../../../../../extension/src/protocol.js'),
  'utf8',
);
const context = vm.createContext({});
vm.runInContext(source, context);
const helper = vm.runInContext('({ HANDOFF_PROTOCOL, HANDOFF_ERRORS })', context) as {
  HANDOFF_PROTOCOL: {
    version: number;
    versions: readonly number[];
    pageSource: string;
    helperSource: string;
  };
  HANDOFF_ERRORS: readonly string[];
};

/** The message types the header comment lists under one sender's heading. */
function commentedTypes(heading: string): string[] {
  const header = source.slice(0, source.indexOf('/**'));
  const start = header.indexOf(heading);
  expect(start, `protocol.js lists no messages under "${heading}"`).toBeGreaterThanOrEqual(0);
  const section = header.slice(start).split(/\n\/\/\s*\n/)[0];
  return [...new Set([...section.matchAll(/\{ type: "([a-z-]+)"/g)].map((m) => m[1]))];
}

describe("the SPA's copy of the Handoff protocol", () => {
  it('speaks the version the helper announces itself in', () => {
    expect(HANDOFF_PROTOCOL.version).toBe(helper.HANDOFF_PROTOCOL.version);
    expect(helper.HANDOFF_PROTOCOL.versions).toContain(HANDOFF_PROTOCOL.version);
  });

  it('uses the same source strings', () => {
    expect(HANDOFF_PROTOCOL.pageSource).toBe(helper.HANDOFF_PROTOCOL.pageSource);
    expect(HANDOFF_PROTOCOL.helperSource).toBe(helper.HANDOFF_PROTOCOL.helperSource);
  });

  it('knows the same error codes', () => {
    expect([...HANDOFF_ERRORS].sort()).toEqual([...helper.HANDOFF_ERRORS].sort());
  });

  it('knows the same message types from the page and from the helper', () => {
    expect([...PAGE_MESSAGE_TYPES].sort()).toEqual(commentedTypes('From the page').sort());
    expect([...HELPER_MESSAGE_TYPES].sort()).toEqual(commentedTypes('From the helper').sort());
  });
});
