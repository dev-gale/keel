import { Fragment, type ReactNode } from 'react';

const listItem = /^\s*(?:(\d+)\.|[-*])\s+(.+)$/;
const inlineToken = /(`[^`]+`|\*\*[^*]+\*\*)/g;

function inline(text: string): ReactNode[] {
  let offset = 0;
  return text.split(inlineToken).map((part) => {
    const key = offset;
    offset += part.length;
    if (part.startsWith('`') && part.endsWith('`') && part.length > 2) {
      return <code key={key}>{part.slice(1, -1)}</code>;
    }
    if (part.startsWith('**') && part.endsWith('**') && part.length > 4) {
      return <strong key={key}>{part.slice(2, -2)}</strong>;
    }
    return part;
  });
}

export function Markdown({ content }: { content: string }) {
  const lines = content.replace(/^---\r?\n[\s\S]*?\r?\n---(?:\r?\n|$)/, '').split(/\r?\n/);
  const blocks: ReactNode[] = [];
  let cursor = 0;
  while (cursor < lines.length) {
    const start = cursor;
    const line = lines[cursor++];
    if (!line.trim()) continue;

    if (line.startsWith('```')) {
      const code: string[] = [];
      while (cursor < lines.length && !/^```\s*$/.test(lines[cursor])) code.push(lines[cursor++]);
      if (cursor < lines.length) cursor++;
      blocks.push(<pre key={start} className="ai-integration-code"><code>{code.join('\n')}</code></pre>);
      continue;
    }

    const heading = /^(#{1,6})\s+(.+)$/.exec(line);
    if (heading) {
      const Heading = (['h1', 'h2', 'h3', 'h4', 'h5', 'h6'] as const)[heading[1].length - 1];
      blocks.push(<Heading key={start}>{inline(heading[2])}</Heading>);
      continue;
    }

    const first = listItem.exec(line);
    if (first) {
      const ordered = first[1] !== undefined;
      const items = [<li key={start}>{inline(first[2])}</li>];
      for (let next = listItem.exec(lines[cursor] ?? ''); next && (next[1] !== undefined) === ordered; next = listItem.exec(lines[cursor] ?? '')) {
        items.push(<li key={cursor}>{inline(next[2])}</li>);
        cursor++;
      }
      blocks.push(ordered ? <ol key={start} start={Number(first[1])}>{items}</ol> : <ul key={start}>{items}</ul>);
      continue;
    }

    const paragraph = [line];
    while (cursor < lines.length && lines[cursor].trim() && !/^(?:#{1,6}\s|```)/.test(lines[cursor]) && !listItem.test(lines[cursor])) {
      paragraph.push(lines[cursor++]);
    }
    blocks.push(<p key={start}>{inline(paragraph.join(' '))}</p>);
  }
  return <Fragment>{blocks}</Fragment>;
}
