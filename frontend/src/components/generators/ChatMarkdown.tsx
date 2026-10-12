import React, { useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import remarkBreaks from 'remark-breaks';
import rehypeHighlight from 'rehype-highlight';
import { CheckOutlined, CopyOutlined, FileTextOutlined } from '@ant-design/icons';
import type { Root, RootContent, Text } from 'mdast';

// Models sometimes wrap the whole answer in a Markdown code fence.
// Unwrap only explicitly labelled Markdown, keeping actual code untouched.
function unwrapMarkdown(content: string, streaming = false): string {
  const wrapper = content.match(/^\s*(`{3,}|~{3,})(?:markdown|md)\s*\r?\n([\s\S]*)$/i);
  if (!wrapper) return content;
  const closing = new RegExp(`\\r?\\n${wrapper[1]}\\s*$`);
  if (closing.test(wrapper[2])) return wrapper[2].replace(closing, '');
  return streaming ? wrapper[2] : content;
}

// Preprocess markdown to fix common model output quirks, such as whitespace inside `** 文本 **`
function preprocessMarkdown(content: string, streaming = false): string {
  let text = unwrapMarkdown(content, streaming);
  // Fix spaces inside bold/italic markers which break CommonMark left/right flanking rules
  text = text.replace(/\*\*\s+([^\n*]+?)\s+\*\*/g, '**$1**');
  text = text.replace(/\*\*\s+([^\n*]+?)\*\*/g, '**$1**');
  text = text.replace(/\*\*([^\n*]+?)\s+\*\*/g, '**$1**');
  text = text.replace(/(?<!\*)\*\s+([^\n*]+?)\s+\*(?!\*)/g, '*$1*');
  return repairDanglingEmphasis(text, streaming);
}

// A streaming model can leave one emphasis delimiter behind (for example,
// `*心理悬疑` or a sentence ending in `*`). Keep that delimiter from leaking
// into the rendered answer by closing it at the end of the current line. Code
// fences, list bullets, thematic breaks and inline code are left untouched.
function repairDanglingEmphasis(text: string, streaming: boolean): string {
  if (streaming) return text;
  let fenced = false;
  return text.split('\n').map((line) => {
    if (/^\s{0,3}(`{3,}|~{3,})/.test(line)) {
      fenced = !fenced;
      return line;
    }
    if (fenced || /^\s*(?:\*{3,}|-{3,}|_{3,})\s*$/.test(line)) {
      return line;
    }

    const listPrefix = line.match(/^\s{0,3}(?:[*+-]|\d+[.)])\s+/)?.[0] || '';
    const body = line.slice(listPrefix.length);
    const source = body.replace(/`[^`]*`/g, '');
    const delimiterGroups = source.match(/(?<!\\)\*{1,3}/g) || [];
    const dangling = [3, 2, 1].map((size) => '*'.repeat(size)).find(
      (group) => delimiterGroups.filter((item) => item === group).length % 2 === 1,
    );
    if (!dangling) return line;

    // A multiplication symbol or a spaced-out literal asterisk is not an
    // emphasis delimiter. Only repair a marker touching text.
    const marker = source.match(/(?<!\\)\*{1,3}(?=\S)/)?.[0] === dangling;
    if (!marker && body.endsWith(dangling)) {
      return line.slice(0, -dangling.length);
    }
    return marker ? `${line}${dangling}` : line;
  }).join('\n');
}

// Repair unparsed asterisks in text nodes, regardless of Chinese or alphanumeric content
function remarkEmphasisFix({ streaming = false }: { streaming?: boolean } = {}) {
  return (tree: Root, file: { value: unknown }) => {
    const visit = (parent: { children: RootContent[] }) => {
      parent.children = parent.children.flatMap(node => {
        if ('children' in node && node.type !== 'strong' && node.type !== 'emphasis') {
          visit(node as { children: RootContent[] });
        }
        if (node.type !== 'text') return [node];
        const raw = node.position && String(file.value).slice(node.position.start.offset, node.position.end.offset);
        if (streaming && !raw?.includes('\\*') && node.position?.end?.offset === String(file.value).length) {
          node.value = node.value.replace(/(^|[\s：:，。！？])\*{1,3}(?=[^\s*][^*\n]*$)/, '$1').replace(/\*{1,3}$/, '');
        }
        const pieces: RootContent[] = [];
        const matcher = /(\*{1,3})([^*\n]+?)\1/g;
        let offset = 0;
        let match;
        while ((match = matcher.exec(node.value))) {
          if (match.index > offset) {
            pieces.push({ type: 'text', value: node.value.slice(offset, match.index) } as Text);
          }
          const level = match[1].length;
          const textVal = match[2];
          if (level === 3) {
            pieces.push({
              type: 'strong',
              children: [{ type: 'emphasis', children: [{ type: 'text', value: textVal }] }],
            });
          } else if (level === 2) {
            pieces.push({
              type: 'strong',
              children: [{ type: 'text', value: textVal }],
            });
          } else {
            pieces.push({
              type: 'emphasis',
              children: [{ type: 'text', value: textVal }],
            });
          }
          offset = match.index + match[0].length;
        }
        if (!offset) return [node];
        if (offset < node.value.length) {
          pieces.push({ type: 'text', value: node.value.slice(offset) } as Text);
        }
        return pieces;
      });
    };
    visit(tree);
  };
}

function extractText(node: React.ReactNode): string {
  if (typeof node === 'string') return node;
  if (typeof node === 'number') return String(node);
  if (!node) return '';
  if (Array.isArray(node)) return node.map(extractText).join('');
  if (React.isValidElement(node)) {
    const props = node.props as { children?: React.ReactNode };
    return props && props.children ? extractText(props.children) : '';
  }
  return '';
}

function formatLanguage(rawLang: string): string {
  const clean = (rawLang || '').toLowerCase().trim();
  if (!clean || clean === 'txt' || clean === 'text' || clean === 'plaintext') return '纯文本';
  if (clean === 'md' || clean === 'markdown') return 'Markdown';
  if (clean === 'js' || clean === 'javascript') return 'JavaScript';
  if (clean === 'ts' || clean === 'typescript') return 'TypeScript';
  if (clean === 'py' || clean === 'python') return 'Python';
  if (clean === 'json') return 'JSON';
  if (clean === 'html') return 'HTML';
  if (clean === 'css') return 'CSS';
  if (clean === 'sql') return 'SQL';
  if (clean === 'bash' || clean === 'sh' || clean === 'shell') return 'Shell';
  if (clean === 'xml') return 'XML';
  if (clean === 'yaml' || clean === 'yml') return 'YAML';
  return clean.toUpperCase();
}

function CodeBlock({ children, ...props }: React.HTMLAttributes<HTMLPreElement>) {
  const [copied, setCopied] = useState(false);
  const text = extractText(children);
  const codeEl = React.Children.toArray(children)[0];
  const className = (React.isValidElement(codeEl) ? (codeEl.props as any)?.className : '') || '';
  const match = /language-(\w+)/.exec(className);
  const lang = match ? match[1] : '';

  // Default to wrapped mode for prose, txt, markdown, or unspecified fences so novels/stories wrap naturally
  const isTextLike = !lang || ['txt', 'text', 'plaintext', 'markdown', 'md'].includes(lang.toLowerCase());
  const [isWrapped, setIsWrapped] = useState(isTextLike);

  const handleCopy = async () => {
    const cleanText = text.replace(/\r\n/g, '\n').trimEnd();
    try {
      if (navigator?.clipboard?.writeText) {
        await navigator.clipboard.writeText(cleanText);
      } else {
        throw new Error('Clipboard API unavailable');
      }
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      try {
        const textarea = document.createElement('textarea');
        textarea.value = cleanText;
        textarea.style.position = 'fixed';
        textarea.style.opacity = '0';
        document.body.appendChild(textarea);
        textarea.select();
        document.execCommand('copy');
        document.body.removeChild(textarea);
        setCopied(true);
        setTimeout(() => setCopied(false), 2000);
      } catch {
        // Fallback failed
      }
    }
  };

  return (
    <div className="ac-code-block-wrapper">
      <div className="ac-code-block-header">
        <div className="ac-code-header-left">
          <span className="ac-code-dots" aria-hidden="true">
            <span className="ac-code-dot red" />
            <span className="ac-code-dot yellow" />
            <span className="ac-code-dot green" />
          </span>
          <span className="ac-code-lang-tag">
            <FileTextOutlined className="ac-code-lang-icon" />
            {formatLanguage(lang)}
          </span>
        </div>
        <div className="ac-code-header-actions">
          <button
            type="button"
            className={`ac-code-tool-btn ${isWrapped ? 'is-active' : ''}`}
            onClick={() => setIsWrapped(!isWrapped)}
            title={isWrapped ? '切换为单行模式（不自动换行）' : '切换为自动换行模式'}
          >
            <span>{isWrapped ? '自动换行' : '单行显示'}</span>
          </button>
          <button
            type="button"
            className={`ac-code-tool-btn ac-code-copy-btn ${copied ? 'is-copied' : ''}`}
            onClick={handleCopy}
            title="复制代码内容"
          >
            {copied ? <CheckOutlined style={{ color: '#10b981' }} /> : <CopyOutlined />}
            <span>{copied ? '已复制' : '复制'}</span>
          </button>
        </div>
      </div>
      <pre {...props} className={`ac-code-pre ${isWrapped ? 'is-wrapped' : 'is-nowrap'}`}>
        {children}
      </pre>
    </div>
  );
}

export default function ChatMarkdown({ content, streaming = false }: { content: string; streaming?: boolean }) {
  return (
    <div className={`ac-markdown-content ${streaming ? 'is-streaming' : ''}`}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm, remarkBreaks, [remarkEmphasisFix, { streaming }]]}
        rehypePlugins={[[rehypeHighlight, { detect: false, ignoreMissing: true }]]}
        components={{
          pre: CodeBlock,
          a: ({ children, href }) => (
            <a href={href} target="_blank" rel="noopener noreferrer" className="ac-markdown-link">
              {children}
            </a>
          ),
          table: ({ children }) => (
            <div className="ac-markdown-table-wrapper">
              <table className="ac-markdown-table">{children}</table>
            </div>
          ),
          blockquote: ({ children }) => (
            <blockquote className="ac-markdown-quote">{children}</blockquote>
          ),
        }}
      >
        {preprocessMarkdown(content, streaming)}
      </ReactMarkdown>
      {streaming && Boolean(content) && <span className="ac-streaming-cursor" aria-hidden="true" />}
    </div>
  );
}
