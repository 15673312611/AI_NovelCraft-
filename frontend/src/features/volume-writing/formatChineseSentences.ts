// This page intentionally keeps its original sentence formatting rules.

export const formatChineseSentences = (input: string): string => {
    if (!input) return '';
    let text = input.replace(/\r\n?/g, '\n');
    // 优先处理：标点簇 + 末引号 + 开引号 -> 保留末引号在本行，之后空一行再开始下一段
    text = text.replace(/([。？！]+)\s*(["'])\s*([""'])/g, '$1 $2\n\n$3');
    // 其次：标点簇 + 末引号（后面不是开引号）-> 在末引号后换行
    text = text.replace(/([。？！]+)\s*(["'])(?!\s*[""'])\s*/g, '$1 $2\n');
    // 再者：标点簇后直接换行（后面没有末引号）
    text = text.replace(/([。？！]+)(?!\s*[""'])\s*/g, '$1\n');
    // 行级清理：去除每行首部的空白（含全角空格），以及行尾空白
    text = text
      .split('\n')
      .map(line => line.replace(/^[\t \u3000]+/g, '').replace(/\s+$/g, ''))
      .join('\n');
    return text;
  };
