// Local stand-in for the websites Lantern fetches during end-to-end tests:
// RSS feeds under /feeds/<name>.xml and article pages under /articles/<slug>.
import { createServer } from 'node:http';

interface Article {
  slug: string;
  title: string;
  paragraphs: Array<string>;
}

interface Feed {
  title: string;
  description: string;
  articles: Array<Article>;
}

const paragraphs = (topic: string): Array<string> => [
  `${topic} begins with a quiet evening and a long list of unread posts.`,
  `Reading one article at a time leaves room to think about ${topic.toLowerCase()} instead of skimming headlines.`,
  'A small, self-hosted reader keeps the list short, the pages clean, and the attention on the words themselves.',
  'Saved pages wait patiently until there is time, and feeds bring new posts without any algorithm deciding what matters.',
];

const article = (slug: string, title: string): Article => ({
  slug,
  title,
  paragraphs: paragraphs(title),
});

const eveningReading = article('evening-reading', 'Evening Reading');

const feeds: Record<string, Feed> = {
  'lantern-notes': {
    title: 'Lantern Notes',
    description: 'Notes about calm reading.',
    articles: [eveningReading, article('morning-pages', 'Morning Pages')],
  },
  'gesture-notes': {
    title: 'Gesture Notes',
    description: 'Articles for touch reader navigation.',
    articles: [
      {
        slug: 'gesture-first',
        title: 'Gesture First',
        paragraphs: Array.from({ length: 6 }, () =>
          paragraphs('Gesture First')
        ).flat(),
      },
      article('gesture-second', 'Gesture Second'),
      article('gesture-third', 'Gesture Third'),
    ],
  },
  'go-blog': {
    title: 'Go Blog',
    description: 'Posts about Go.',
    articles: [article('go-generics', 'Go Generics in Practice')],
  },
  'rust-blog': {
    title: 'Rust Blog',
    description: 'Posts about Rust.',
    articles: [article('rust-ownership', 'Rust Ownership Explained')],
  },
};

const pages: Record<string, Article> = Object.fromEntries(
  [
    eveningReading,
    article('slow-reading', 'The Art of Slow Reading'),
    article('external-api', 'Saved Through The External API'),
    article('bookmark-existing', 'An Existing Bookmark'),
    article('bookmark-unread', 'A Bookmark for Later'),
    article('bookmark-read', 'A Finished Bookmark'),
  ].map((entry) => [entry.slug, entry])
);

const port = Number(process.argv[2]);
const origin = `http://127.0.0.1:${port}`;

const escapeXml = (text: string): string =>
  text
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;');

const articleBody = (entry: Article): string =>
  entry.paragraphs.map((text) => `<p>${text}</p>`).join('');

const rssItem = (entry: Article, index: number): string => {
  const published = new Date(Date.now() - (index + 1) * 3_600_000);
  return `<item>
<title>${escapeXml(entry.title)}</title>
<link>${origin}/articles/${entry.slug}</link>
<guid>${origin}/articles/${entry.slug}</guid>
<pubDate>${published.toUTCString()}</pubDate>
<description>${escapeXml(articleBody(entry))}</description>
</item>`;
};

const rss = (name: string, feed: Feed): string => `<?xml version="1.0"?>
<rss version="2.0"><channel>
<title>${escapeXml(feed.title)}</title>
<link>${origin}/</link>
<description>${escapeXml(feed.description)}</description>
<atom:link xmlns:atom="http://www.w3.org/2005/Atom" rel="self" href="${origin}/feeds/${name}.xml"/>
${feed.articles.map(rssItem).join('\n')}
</channel></rss>`;

const html = (entry: Article): string => `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>${entry.title}</title></head>
<body><header><nav><a href="/">Home</a></nav></header>
<main><article><h1>${entry.title}</h1>${articleBody(entry)}</article></main>
<footer>Fixture site</footer></body></html>`;

const route = (path: string): [number, string, string] => {
  const feedName = /^\/feeds\/([\w-]+)\.xml$/.exec(path)?.[1];
  const feed = feedName ? feeds[feedName] : undefined;
  if (feedName && feed)
    return [200, 'application/rss+xml', rss(feedName, feed)];
  const slug = /^\/articles\/([\w-]+)$/.exec(path)?.[1];
  const page = slug ? pages[slug] : undefined;
  if (page) return [200, 'text/html', html(page)];
  if (path === '/healthz') return [200, 'text/plain', 'ok'];
  return [404, 'text/plain', 'not found'];
};

createServer((req, res) => {
  const [status, type, body] = route(new URL(req.url ?? '/', origin).pathname);
  res.writeHead(status, { 'content-type': `${type}; charset=utf-8` });
  res.end(body);
}).listen(port, '127.0.0.1');
