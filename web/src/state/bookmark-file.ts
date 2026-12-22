export interface Bookmark {
  url: string;
  read: boolean;
}

export function parseBookmarks(html: string): Array<Bookmark> {
  const document = new DOMParser().parseFromString(html, 'text/html');
  const seen = new Set<string>();
  const entries: Array<Bookmark & { date: number }> = [];
  for (const link of document.querySelectorAll('a[href]')) {
    const url = link.getAttribute('href')?.trim() ?? '';
    if (!/^https?:/i.test(url) || seen.has(url)) continue;

    seen.add(url);
    const date = Number(link.getAttribute('ADD_DATE'));
    entries.push({
      url,
      read: link.getAttribute('TOREAD') === '0',
      date: Number.isFinite(date) ? date : 0,
    });
  }

  return entries
    .sort((a, b) => a.date - b.date)
    .map(({ url, read }) => ({ url, read }));
}
