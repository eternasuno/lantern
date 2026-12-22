import { expect, it } from 'vitest';
import { parseBookmarks } from '../src/state/bookmark-file';

it('flattens browser folders into unique web links in stable oldest-first order', () => {
  const html = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
    <DL><p>
      <DT><A HREF="https://example.org/new" ADD_DATE="100" TOREAD="1">New</A>
      <DT><H3>Reading</H3>
      <DL><p>
        <DT><A HREF="https://example.org/z?a=1&amp;b=2" ADD_DATE="20" TOREAD="0">Read</A>
        <DT><H3>Archive</H3>
        <DL><p>
          <DT><A HREF="mailto:reader@example.org">Mail</A>
          <DT><A HREF="file:///notes">Notes</A>
          <DT><A HREF="http://example.org/undated">Undated</A>
          <DT><A HREF="https://example.org/a" ADD_DATE="20" TOREAD="false">Tie</A>
        </DL><p>
      </DL><p>
      <DT><A HREF=" https://example.org/new ">Repeat</A>
    </DL><p>`;

  expect(parseBookmarks(html)).toEqual([
    { url: 'http://example.org/undated', read: false },
    { url: 'https://example.org/z?a=1&b=2', read: true },
    { url: 'https://example.org/a', read: false },
    { url: 'https://example.org/new', read: false },
  ]);
});

it('leaves HTTP address validation and normalization to the server', () => {
  const html = `<a href="https://example.org:99999/">Invalid port</a>
    <a href=" HTTPS://EXAMPLE.ORG/ ">Uppercase</a>
    <a href="https://example.org/">Lowercase</a>`;

  expect(parseBookmarks(html)).toEqual([
    { url: 'https://example.org:99999/', read: false },
    { url: 'HTTPS://EXAMPLE.ORG/', read: false },
    { url: 'https://example.org/', read: false },
  ]);
});
