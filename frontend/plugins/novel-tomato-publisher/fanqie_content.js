(function () {
  'use strict';

  if (window.__novelTomatoPublisherInstalled) return;
  window.__novelTomatoPublisherInstalled = true;

  const VERSION = '1.3.3';
  const ROOT_ID = 'novel-tomato-publisher-root';
  const SOURCE = 'tomato-publisher-extension';
  const PAGE_URL_HINT = '/main/writer';
  const AUTHOR_CENTER_ROOT = '/main/writer';
  const AUTHOR_CENTER_URL = 'https://fanqienovel.com/main/writer/book-manage';
  // The writer center has used both /:bookId/publish and /publish/:bookId
  // routes.  The DOM check below remains the primary signal, but accepting
  // both routes avoids dropping a resumed task during a routing rollout.
  const EDITOR_ROUTE_RE = /\/main\/writer\/(?:\d+\/publish|publish(?:\/\d+)?)(?:[\/?#]|$)/;
  const NOVEL_CREATE_ROUTE_RE = /\/main\/writer\/(?:create|book\/create|book-manage\/create|novel\/create|new-book)(?:[\/?#]|$)/;
  let activePlan = null;
  let panelRoot = null;
  let isRunning = false;
  let stopRequested = false;
  let preparedChapter = null;
  let manualWatchRunning = false;
  let scheduledRunTimer = null;
  let navigationResumeTimer = null;
  let activeRunId = null;
  let scheduledRemoteRunId = null;
  let lastStatus = '等待创作系统同步发布计划';
  let collapsed = false;
  let novelCreateAttempted = false;
  let runtimeUnavailable = false;
  let progressToast = null;
  let progressToastTimer = null;

  const NAVIGATION_RUN_KEY = 'novel-tomato-publisher-run-after-navigation';

  function sendRuntime(type, payload, callback) {
    if (runtimeUnavailable) {
      if (callback) callback(null);
      return;
    }
    try {
      chrome.runtime.sendMessage({ type: type, payload: payload || {} }, function (response) {
        try {
          if (chrome.runtime.lastError) {
            if (callback) callback(null);
            return;
          }
          if (callback) callback(response || null);
        } catch (error) {
          runtimeUnavailable = true;
          if (callback) callback(null);
        }
      });
    } catch (error) {
      runtimeUnavailable = true;
      if (callback) callback(null);
    }
  }

  function isVisible(element) {
    if (!element || element.nodeType !== 1) return false;
    if (element.closest('#' + ROOT_ID)) return false;
    const style = window.getComputedStyle(element);
    if (style.display === 'none' || style.visibility === 'hidden' || style.opacity === '0') return false;
    const rect = element.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0;
  }

  function isEnabled(element) {
    return Boolean(element)
      && !element.disabled
      && element.getAttribute('aria-disabled') !== 'true'
      && !element.classList.contains('arco-btn-disabled')
      && !element.classList.contains('byte-btn-disabled');
  }

  function textOf(element) {
    return String(element && (element.innerText || element.textContent) || '').replace(/\s+/g, ' ').trim();
  }

  function pageHasLoginPrompt() {
    const loginForm = findVisibleElement([
      '#slogin-pc-login-form',
      '.writer-login__content__form',
      'input[placeholder*="手机号"]',
      'input[placeholder*="验证码"]'
    ]);
    if (loginForm) return true;
    return Array.from(document.querySelectorAll('a,button,[role="button"],[class*="login"]')).some(function (element) {
      if (!isVisible(element)) return false;
      const text = textOf(element);
      return /^(登录|立即登录|登录\/注册|去登录|验证码登录|扫码登录)$/.test(text)
        || (element.className && String(element.className).toLowerCase().includes('login') && /登录/.test(text));
    });
  }

  function pageHasVerificationPrompt() {
    const selectors = [
      '[class*="captcha"]',
      '[id*="captcha"]',
      '[class*="verify"]',
      '[class*="verification"]',
      '[class*="slider"]'
    ];
    if (selectors.some(function (selector) {
      return Array.from(document.querySelectorAll(selector)).some(isVisible);
    })) {
      return true;
    }
    return Array.from(document.querySelectorAll('body *')).some(function (element) {
      if (!isVisible(element) || element.children.length > 2) return false;
      const text = textOf(element);
      return text.length > 1 && text.length < 80 && /(滑动验证|安全验证|验证码|人机验证)/.test(text);
    });
  }

  function collectDocuments() {
    const documents = [document];
    Array.from(document.querySelectorAll('iframe')).forEach(function (frame) {
      try {
        if (frame.contentDocument) documents.push(frame.contentDocument);
      } catch (error) {
        // Cross-origin frames cannot be inspected by the extension.
      }
    });
    return documents;
  }

  function findVisibleElement(selectors, predicate) {
    const allSelectors = Array.isArray(selectors) ? selectors : [selectors];
    for (const currentDocument of collectDocuments()) {
      for (const selector of allSelectors) {
        let elements = [];
        try {
          elements = Array.from(currentDocument.querySelectorAll(selector));
        } catch (error) {
          continue;
        }
        for (const element of elements) {
          if (!isVisible(element)) continue;
          if (predicate && !predicate(element)) continue;
          return element;
        }
      }
    }
    return null;
  }

  function isTextField(element) {
    return Boolean(element) && (element.tagName === 'INPUT'
      || element.tagName === 'TEXTAREA'
      || element.isContentEditable
      || element.getAttribute('contenteditable') === 'true');
  }

  function fieldDescriptor(element) {
    if (!element) return '';
    const parent = element.parentElement;
    return [
      element.getAttribute('placeholder'),
      element.getAttribute('name'),
      element.getAttribute('aria-label'),
      element.getAttribute('data-testid'),
      element.className,
      parent && parent.className,
      parent && parent.getAttribute('data-testid'),
      parent && textOf(parent)
    ].filter(Boolean).join(' ').replace(/\s+/g, ' ').trim();
  }

  function findChapterFields() {
    const candidates = [];
    collectDocuments().forEach(function (currentDocument) {
      Array.from(currentDocument.querySelectorAll('input,textarea,[contenteditable="true"]')).forEach(function (element) {
        if (!isVisible(element) || !isTextField(element) || element.closest('#' + ROOT_ID)) return;
        const descriptor = fieldDescriptor(element);
        const rect = element.getBoundingClientRect();
        let numberScore = 0;
        let titleScore = 0;
        if (/章节号|章号|章节序号|序号|阿拉伯数字|第\s*\d*\s*章|chapter[\s_-]*(?:no|number|index)/i.test(descriptor)) numberScore += 1000;
        if (/章节标题|章节名|章名|标题|chapter[\s_-]*title|title/i.test(descriptor)) titleScore += 1000;
        if (element.type === 'number') numberScore += 700;
        if (/^(?:\s*第?\s*\d+\s*章?\s*)$/.test(String(element.value || ''))) numberScore += 500;
        if (/新章节\s*\d*|第\s*\d+\s*章/.test(String(element.value || ''))) titleScore += 140;
        if (/number|index|serial|chapterno|chapter-number|chapter_number/.test(String(element.className || '').toLowerCase())) numberScore += 80;
        if (/title|name/.test(String(element.className || '').toLowerCase())) titleScore += 80;
        const size = Math.max(1, rect.width) * Math.max(1, rect.height);
        candidates.push({ element: element, numberScore: numberScore + size / 100000, titleScore: titleScore + size / 100000 });
      });
    });
    const explicitTitle = findVisibleElement([
      '.serial-editor-title input[placeholder*="请输入标题"]',
      '.serial-editor-title input[placeholder*="章节标题"]',
      'input[placeholder*="请输入标题"]',
      'input[placeholder*="章节标题"]'
    ], isTextField);
    const explicitNumber = findVisibleElement([
      '.serial-editor-title input[placeholder*="章节序号"]',
      '.serial-editor-title input[placeholder*="阿拉伯数字"]',
      '.serial-editor-title input[placeholder*="序号"]',
      'input[placeholder*="章节序号"]',
      'input[placeholder*="阿拉伯数字"]',
      'input[placeholder*="序号"]',
      'input[aria-label*="序号"]',
      'input[name*="chapterNo" i]',
      'input[name*="chapterNumber" i]'
    ], isTextField);
    const numberCandidates = candidates.filter(function (item) { return item.numberScore >= 700; }).sort(function (a, b) { return b.numberScore - a.numberScore; });
    const titleCandidates = candidates.filter(function (item) { return item.titleScore >= 140; }).sort(function (a, b) { return b.titleScore - a.titleScore; });
    const chapterNumberInput = explicitNumber || (numberCandidates[0] && numberCandidates[0].element);
    const titleInput = titleCandidates.find(function (item) {
      return item.element !== chapterNumberInput && !/新章节\s*\d+/.test(String(item.element.value || ''));
    }) || titleCandidates.find(function (item) { return item.element !== chapterNumberInput; });
    return {
      chapterNumberInput: chapterNumberInput || null,
      titleInput: explicitTitle || (titleInput ? titleInput.element : null)
    };
  }

  function findTitleInput() {
    const fields = findChapterFields();
    if (fields.titleInput) return fields.titleInput;
    return findVisibleElement([
      '.serial-editor-title input[placeholder*="请输入标题"]',
      'input[placeholder*="请输入标题"]',
      '.serial-editor-title input[placeholder*="章节标题"]',
      '.serial-editor-title input.serial-input',
      '.serial-editor-title .serial-input',
      '.serial-editor-title .byte-input',
      '.serial-editor-title input',
      '.serial-editor-title textarea',
      '.serial-editor-title [contenteditable="true"]',
      'input[placeholder*="章节标题"]',
      'input[placeholder*="章节名"]',
      'input[placeholder*="标题"]',
      'textarea[placeholder*="章节标题"]',
      'input[name*="chapterTitle"]',
      'input[name*="title"]',
      '[data-testid*="chapter-title"] input',
      '[class*="chapter-title"] input',
      '[class*="title-input"] input'
    ], function (element) {
      return isTextField(element) && !/章节号|章号/.test(fieldDescriptor(element));
    });
  }

  function normalizePublishTitle(title, chapterNumber) {
    const value = String(title || '').trim();
    return value.replace(/^第\s*(?:\d+|[零〇一二两三四五六七八九十百千万]+)\s*章\s*[：:·\-—]?\s*/u, '').trim()
      || ('第' + chapterNumber + '章');
  }

  function formatPublishTitle(title, chapterNumber) {
    const cleanTitle = normalizePublishTitle(title, chapterNumber);
    if (/^第\s*(?:\d+|[零〇一二两三四五六七八九十百千万]+)\s*章\s+/u.test(cleanTitle)) {
      return cleanTitle;
    }
    return '第' + chapterNumber + '章 ' + cleanTitle;
  }

  function prepareChapterForPublish(chapter) {
    const rawContent = String(chapter && chapter.content || '').replace(/\r\n?/g, '\n').trim();
    const firstLineMatch = rawContent.match(/^第\s*(?:\d+|[零〇一二两三四五六七八九十百千万]+)\s*章\s*[：:·\-—\s]+([^\n]{1,80})(?:\n|$)/u);
    const sourceTitle = normalizePublishTitle(chapter && chapter.title, chapter && chapter.chapterNumber);
    const isPlaceholder = !sourceTitle || /^第\s*(?:\d+|[零〇一二两三四五六七八九十百千万]+)\s*章$/u.test(sourceTitle) || /^新章节\s*\d*$/u.test(sourceTitle);
    const title = firstLineMatch && (isPlaceholder || sourceTitle === '未命名章节')
      ? firstLineMatch[1].trim()
      : sourceTitle;
    const content = firstLineMatch
      ? rawContent.slice(firstLineMatch[0].length).trimStart()
      : rawContent;
    return Object.assign({}, chapter, { title: title, content: content });
  }

  function normalizePublishContent(content) {
    return String(content || '')
      .replace(/\r\n?/g, '\n')
      .replace(/[ \t\u3000]*\n+[ \t\u3000]*/g, '\n')
      .replace(/\n{3,}/g, '\n\n')
      .trim();
  }

  function cleanChapterTitle(title, chapterNumber) {
    const fallback = '第' + chapterNumber + '章';
    const cleaned = String(title || '')
      .replace(/^\s*第\s*(?:\d+|[零〇一二两三四五六七八九十百千万]+)\s*章\s*[：:·\-—]?\s*/u, '')
      .trim();
    return cleaned || fallback;
  }

  function findContentEditor() {
    const preferred = findVisibleElement([
      '.syl-editor-container .ProseMirror',
      '.serial-editor-content .syl-editor-container .ProseMirror',
      '.publish .syl-editor-container .ProseMirror',
      '.syl-editor .ProseMirror'
    ], function (element) {
      return element.isContentEditable || element.getAttribute('contenteditable') === 'true';
    });
    if (preferred) return preferred;

    const candidates = [];
    collectDocuments().forEach(function (currentDocument) {
      const selectors = [
        '[contenteditable="true"]',
        'textarea[placeholder*="正文"]',
        'textarea[placeholder*="内容"]',
        'textarea[name*="content"]',
        'textarea',
        '[role="textbox"]',
        '.ProseMirror',
        '.ql-editor'
      ];
      selectors.forEach(function (selector) {
        Array.from(currentDocument.querySelectorAll(selector)).forEach(function (element) {
          if (!isVisible(element)
            || element.closest('header,nav,aside,.serial-editor-title,.author-speak,.outline-editor')) return;
          const rect = element.getBoundingClientRect();
          const marker = (element.className && String(element.className) || '').toLowerCase();
          const placeholder = String(element.getAttribute('placeholder') || '').toLowerCase();
          let score = rect.width * rect.height;
          if (element.getAttribute('contenteditable') === 'true') score += 100000;
          if (/editor|content|chapter|正文|内容/.test(marker + placeholder)) score += 50000;
          candidates.push({ element: element, score: score });
        });
      });
    });
    candidates.sort(function (a, b) { return b.score - a.score; });
    return candidates[0] ? candidates[0].element : null;
  }

  function comparableText(value) {
    return String(value || '').replace(/\u00a0/g, ' ').replace(/\s+/g, ' ').trim();
  }

  function dispatchInput(element, value) {
    const ownerDocument = element.ownerDocument || document;
    const ownerWindow = ownerDocument.defaultView || window;
    try {
      element.dispatchEvent(new ownerWindow.InputEvent('input', {
        bubbles: true,
        inputType: 'insertText',
        data: value
      }));
    } catch (error) {
      element.dispatchEvent(new ownerWindow.Event('input', { bubbles: true }));
    }
    element.dispatchEvent(new ownerWindow.Event('change', { bubbles: true }));
  }

  function setNativeValue(element, value) {
    if (!element) return;
    const stringValue = String(value || '');
    const ownerDocument = element.ownerDocument || document;
    const ownerWindow = ownerDocument.defaultView || window;
    if (element.isContentEditable || element.getAttribute('contenteditable') === 'true') {
      element.focus();
      try {
        const selection = ownerWindow.getSelection();
        const range = ownerDocument.createRange();
        range.selectNodeContents(element);
        selection.removeAllRanges();
        selection.addRange(range);
        ownerDocument.execCommand('insertText', false, stringValue);
      } catch (error) {
        element.textContent = stringValue;
      }
      if (comparableText(element.innerText || element.textContent) !== comparableText(stringValue)) {
        element.textContent = stringValue;
      }
      dispatchInput(element, stringValue);
      return;
    }

    const prototype = element.tagName === 'TEXTAREA'
      ? ownerWindow.HTMLTextAreaElement.prototype
      : ownerWindow.HTMLInputElement.prototype;
    const setter = Object.getOwnPropertyDescriptor(prototype, 'value') && Object.getOwnPropertyDescriptor(prototype, 'value').set;
    if (setter) {
      setter.call(element, stringValue);
    } else {
      element.value = stringValue;
    }
    dispatchInput(element, stringValue);
    element.dispatchEvent(new ownerWindow.Event('blur', { bubbles: true }));
  }

  function sleep(milliseconds) {
    return new Promise(function (resolve) { window.setTimeout(resolve, milliseconds); });
  }

  function randomDelay(min, max) {
    return sleep(Math.floor(Math.random() * (max - min + 1)) + min);
  }

  function isAuthorCenterPage() {
    return window.location.pathname.indexOf(AUTHOR_CENTER_ROOT) === 0;
  }

  function isChapterEditorPage() {
    return EDITOR_ROUTE_RE.test(window.location.pathname)
      || Boolean(document.querySelector('.publish .serial-editor-title, .publish .syl-editor-container, .serial-editor-content .ProseMirror'));
  }

  function isNovelCreatePage() {
    return NOVEL_CREATE_ROUTE_RE.test(window.location.pathname);
  }

  function findNovelCreateTitleInput() {
    const explicit = findVisibleElement([
      'input[placeholder*="作品名称"]',
      'input[placeholder*="作品名"]',
      'input[placeholder*="书名"]',
      'input[placeholder*="小说名"]',
      'input[name*="bookName" i]',
      'input[name*="novelName" i]',
      'input[name*="title" i]',
      '[data-testid*="book-name"] input',
      '[class*="book-name"] input',
      '[class*="book-title"] input'
    ], isTextField);
    if (explicit) return explicit;

    const candidates = [];
    collectDocuments().forEach(function (currentDocument) {
      Array.from(currentDocument.querySelectorAll('input,textarea,[contenteditable="true"]')).forEach(function (element) {
        if (!isVisible(element) || !isTextField(element) || element.closest('#' + ROOT_ID)) return;
        const descriptor = fieldDescriptor(element);
        if (/章节|正文|内容|简介|作者|笔名|密码|手机号|验证码/.test(descriptor)) return;
        let score = 0;
        if (/作品|书名|小说|title|name/i.test(descriptor)) score += 100;
        if (element.tagName === 'INPUT') score += 20;
        const rect = element.getBoundingClientRect();
        candidates.push({ element: element, score: score + rect.width * rect.height / 100000 });
      });
    });
    candidates.sort(function (left, right) { return right.score - left.score; });
    return candidates[0] ? candidates[0].element : null;
  }

  function findNovelCreateSubmitButton() {
    const candidates = [];
    Array.from(document.querySelectorAll('button,a,[role="button"]')).forEach(function (element) {
      if (!isVisible(element) || !isEnabled(element) || element.closest('#' + ROOT_ID)) return;
      const text = textOf(element);
      if (!/^(创建作品|创建小说|创建|确认创建|完成创建|开始创作|下一步)$/.test(text)) return;
      const href = element.getAttribute('href') || '';
      if (element.tagName === 'A' && href && !/^(?:javascript:|#)/i.test(href)) return;
      let score = /^(?:创建作品|创建小说|确认创建|完成创建)$/.test(text) ? 100 : 70;
      const context = textOf(element.closest('form,main,section,[class*="create"],[class*="book"]'));
      if (/作品|小说|书名/.test(context)) score += 20;
      if (element.closest('form')) score += 80;
      candidates.push({ element: element, score: score });
    });
    candidates.sort(function (left, right) { return right.score - left.score; });
    return candidates[0] ? candidates[0].element : null;
  }

  async function prepareNovelCreatePage() {
    const deadline = Date.now() + 90000;
    let titleInput = null;
    while (Date.now() < deadline) {
      if (stopRequested) return { status: 'stopped' };
      if (pageHasLoginPrompt()) return { status: 'auth' };
      if (pageHasVerificationPrompt()) return { status: 'verification' };
      titleInput = findNovelCreateTitleInput();
      if (titleInput && isVisible(titleInput)) break;
      await sleep(150);
    }
    if (!titleInput) return { status: 'missing' };

    const novelTitle = String(activePlan && activePlan.novelTitle || '').trim();
    if (novelTitle && comparableText(titleInput.value || titleInput.innerText || titleInput.textContent) !== comparableText(novelTitle)) {
      setStatus('正在填入作品名称');
      titleInput.scrollIntoView({ behavior: 'smooth', block: 'center' });
      setNativeValue(titleInput, novelTitle);
      await randomDelay(150, 250);
      if (stopRequested) return { status: 'stopped' };
    }

    // 创建页可能还要求选择题材等信息，只有按钮明确可用时才自动提交。
    const submitButton = findNovelCreateSubmitButton();
    if (!submitButton || novelCreateAttempted) {
      setStatus(submitButton ? '作品名称已填入，请完成创建作品所需信息' : '作品名称已填入，请在页面中完成创建作品');
      return { status: 'waiting-create' };
    }

    novelCreateAttempted = true;
    if (stopRequested) return { status: 'stopped' };
    rememberRunAfterNavigation();
    setStatus('正在创建番茄作品，请稍候');
    const oldUrl = window.location.href;
    submitButton.click();
    const createDeadline = Date.now() + 20000;
    while (Date.now() < createDeadline) {
      if (stopRequested) return { status: 'stopped' };
      if (isChapterEditorPage()) return await waitForEditorElements(90000);
      if (window.location.href !== oldUrl) return { status: 'navigating' };
      await sleep(250);
    }
    setStatus('作品名称已填入，请完成创建作品所需信息');
    return { status: 'waiting-create' };
  }

  function findNextButton() {
    const exact = findVisibleElement([
      'button.publish-button.auto-editor-next',
      '.publish-button.auto-editor-next',
      '[data-apm-action*="Long_Story_Next_Confirm"]'
    ], isEnabled);
    if (exact) return exact;

    return findVisibleElement(['button,a,[role="button"]'], function (element) {
      return isEnabled(element) && textOf(element) === '下一步' && !element.closest('#' + ROOT_ID);
    });
  }

  function findPublishButton() {
    const nextButton = findNextButton();
    if (nextButton) return nextButton;

    const candidates = [];
    Array.from(document.querySelectorAll('button,a,[role="button"]')).forEach(function (element) {
      if (!isVisible(element) || !isEnabled(element) || element.closest('header,nav,aside')) return;
      const text = textOf(element);
      if (!text || text.length > 30 || /新书|作品管理|发布作品|发布小说/.test(text)) return;
      let score = 0;
      if (/发布本章|发布章节/.test(text)) score += 100;
      if (/提交审核/.test(text)) score += 90;
      if (/确认发布|立即发布/.test(text)) score += 80;
      if (/^提交$/.test(text) && element.closest('[role="dialog"],.byte-modal-wrapper,.publish-modal-confirm')) score += 85;
      if (/^发布$/.test(text)) score += 60;
      if (!score) return;
      const rect = element.getBoundingClientRect();
      if (rect.top < 80 && /发布/.test(text)) score -= 40;
      const containerText = textOf(element.closest('main,section,form,[class*="editor"],[class*="publish"],[class*="footer"]'));
      if (/章节|正文|内容|审核/.test(containerText)) score += 20;
      candidates.push({ element: element, score: score, text: text });
    });
    candidates.sort(function (a, b) { return b.score - a.score; });
    return candidates[0] ? candidates[0].element : null;
  }

  function findPublishConfirmButton() {
    const dialogs = [];
    Array.from(document.querySelectorAll('[role="dialog"],.byte-modal-wrapper,.publish-modal-confirm')).forEach(function (element) {
      if (isVisible(element) && !element.closest('#' + ROOT_ID)) dialogs.push(element);
    });

    const searchRoots = dialogs.length > 0 ? dialogs : [document];
    for (const root of searchRoots) {
      const buttons = Array.from(root.querySelectorAll('button,a,[role="button"]'));
      for (const button of buttons) {
        if (!isVisible(button) || !isEnabled(button) || button.closest('#' + ROOT_ID)) continue;
        const text = textOf(button);
        if (/^(提交|发布|确认发布|确认提交|提交审核|立即发布)$/.test(text)) return button;
      }
    }
    return null;
  }

  function markPublishButton(button) {
    if (!button) return;
    button.classList.add('novel-tomato-publisher-highlight');
    button.scrollIntoView({ behavior: 'smooth', block: 'center' });
    window.setTimeout(function () {
      button.classList.remove('novel-tomato-publisher-highlight');
    }, 5000);
  }

  function hasSuccessIndicator() {
    const selectors = [
      '[role="alert"]',
      '[class*="toast"]',
      '[class*="message"]',
      '[class*="notice"]',
      '[class*="success"]',
      '[class*="status"]'
    ];
    return selectors.some(function (selector) {
      return Array.from(document.querySelectorAll(selector)).some(function (element) {
        if (!isVisible(element)) return false;
        return /(发布成功|提交成功|已提交|审核中|已发布|审核完成)/.test(textOf(element));
      });
    });
  }

  async function waitForPublishSuccess(oldUrl, timeout) {
    const deadline = Date.now() + (timeout || 10000);
    while (Date.now() < deadline) {
      if (stopRequested) return false;
      if (hasSuccessIndicator()) return true;
      if (window.location.href !== oldUrl && !pageHasLoginPrompt()) return true;
      await sleep(500);
    }
    return false;
  }

  function dateKey(date) {
    const value = date instanceof Date ? date : new Date(date || Date.now());
    return value.getFullYear() + '-' + String(value.getMonth() + 1).padStart(2, '0') + '-' + String(value.getDate()).padStart(2, '0');
  }

  function publishedToday(plan) {
    const history = Array.isArray(plan && plan.history) ? plan.history : [];
    return history.filter(function (record) {
      return record.status === 'published' && dateKey(record.updatedAt) === dateKey(new Date());
    }).length;
  }

  function historyMap(plan) {
    return new Map((Array.isArray(plan && plan.history) ? plan.history : []).map(function (record) {
      return [Number(record.chapterNumber), record];
    }));
  }

  function chapterQueue(plan) {
    if (!plan || !Array.isArray(plan.chapters)) return [];
    const settings = plan.settings || {};
    const map = historyMap(plan);
    const selected = Array.isArray(plan.selectedChapterNumbers)
      ? plan.selectedChapterNumbers.map(Number).filter(function (number) { return Number.isFinite(number); })
      : [];
    const selectedSet = new Set(selected);
    let chapters = plan.chapters.filter(function (chapter) {
      const number = Number(chapter.chapterNumber);
      return Number.isFinite(number)
        && number >= Number(settings.fromChapter || 1)
        && number <= Number(settings.toChapter || Number.MAX_SAFE_INTEGER)
        && chapter.content
        && String(chapter.content).trim()
        && (!map.get(number) || map.get(number).status !== 'published');
    });
    if (selectedSet.size > 0) {
      const chosen = chapters.filter(function (chapter) { return selectedSet.has(Number(chapter.chapterNumber)); });
      if (chosen.length > 0) chapters = chosen;
    }
    return chapters.sort(function (a, b) { return Number(a.chapterNumber) - Number(b.chapterNumber); });
  }

  function setStatus(text, isError) {
    lastStatus = text;
    if (panelRoot) {
      const status = panelRoot.querySelector('[data-tomato-status]');
      if (status) {
        status.textContent = text;
        status.classList.toggle('is-error', Boolean(isError));
      }
    }
    updateProgressToast(text, Boolean(isError));
  }

  function ensureProgressToast() {
    if (progressToast && document.contains(progressToast)) return progressToast;
    if (!document.body) return null;
    progressToast = document.getElementById('novel-tomato-publisher-progress');
    if (progressToast) return progressToast;
    progressToast = document.createElement('div');
    progressToast.id = 'novel-tomato-publisher-progress';
    progressToast.setAttribute('role', 'status');
    progressToast.setAttribute('aria-live', 'polite');
    progressToast.innerHTML = '<span class="novel-tomato-progress-spinner"></span><span data-tomato-progress-text></span>';
    document.body.appendChild(progressToast);
    return progressToast;
  }

  function updateProgressToast(text, isError) {
    const toast = ensureProgressToast();
    if (!toast) return;
    if (progressToastTimer) {
      window.clearTimeout(progressToastTimer);
      progressToastTimer = null;
    }
    const value = String(text || '');
    const active = /^(开始执行|正在|页面已切换|定时任务已唤起|已检测到页面提交)/.test(value);
    const result = isError || /(?:已填入|发布成功|已暂停|需要.*创建)/.test(value);
    if (!active && !result) {
      toast.classList.remove('is-visible');
      return;
    }
    const label = toast.querySelector('[data-tomato-progress-text]');
    if (label) label.textContent = value;
    toast.classList.toggle('is-error', isError);
    toast.classList.toggle('is-complete', !active && !isError);
    toast.classList.add('is-visible');
    if (!active) {
      progressToastTimer = window.setTimeout(function () {
        toast.classList.remove('is-visible');
      }, isError ? 8000 : 5000);
    }
  }

  function reportResult(chapter, status, message) {
    const payload = {
      novelId: Number(activePlan && activePlan.novelId),
      chapterNumber: Number(chapter.chapterNumber),
      title: String(chapter.title || ('第' + chapter.chapterNumber + '章')),
      status: status,
      message: message || '',
      updatedAt: new Date().toISOString()
    };
    if (activePlan) {
      const records = new Map((Array.isArray(activePlan.history) ? activePlan.history : []).map(function (record) {
        return [Number(record.chapterNumber), record];
      }));
      records.set(payload.chapterNumber, payload);
      activePlan = Object.assign({}, activePlan, {
        history: Array.from(records.values()).sort(function (left, right) {
          return Number(right.chapterNumber) - Number(left.chapterNumber);
        })
      });
      renderPanel();
    }
    return new Promise(function (resolve) {
      let settled = false;
      const finish = function (response) {
        if (settled) return;
        settled = true;
        if (response && response.plan) {
          activePlan = response.plan;
          renderPanel();
        }
        resolve(response || null);
      };
      try {
        sendRuntime('TOMATO_FANQIE_RESULT', payload, finish);
      } catch (error) {
        finish(null);
      }
    });
  }

  function notifyLogin(message) {
    setStatus(message || '请先登录番茄作家中心', true);
    sendRuntime('TOMATO_FANQIE_AUTH_REQUIRED', {
      novelId: Number(activePlan && activePlan.novelId),
      message: message || '请先登录番茄作家中心'
    });
  }

  function getSelectedPlanChapter() {
    const queue = chapterQueue(activePlan);
    const remaining = Math.max(0, Number(activePlan.settings && activePlan.settings.dailyLimit || 2) - publishedToday(activePlan));
    return remaining > 0 ? queue[0] : null;
  }

  async function waitForEditorElements(timeout) {
    const deadline = Date.now() + (timeout || 90000);
    let readySignature = '';
    let readySince = 0;
    while (Date.now() < deadline) {
      if (stopRequested) return { status: 'stopped' };
      if (pageHasLoginPrompt()) return { status: 'auth' };
      if (pageHasVerificationPrompt()) return { status: 'verification' };
      const fields = findChapterFields();
      const titleInput = fields.titleInput || findTitleInput();
      const contentEditor = findContentEditor();
      // 新版番茄编辑器会自动生成章节号，页面上不一定再提供可编辑的
      // 章节号输入框。标题和正文已经是完成填写所需的充分条件；有章节号
      // 字段时再额外填写，不能因为它缺失而放弃正文。
      const usableNumberInput = fields.chapterNumberInput
        && fields.chapterNumberInput !== titleInput
        && isVisible(fields.chapterNumberInput)
        ? fields.chapterNumberInput
        : null;
      if (titleInput && contentEditor
        && isVisible(titleInput)
        && isVisible(contentEditor)) {
        const signature = [usableNumberInput, titleInput, contentEditor]
          .map(function (element) {
            return element ? element.tagName + ':' + fieldDescriptor(element) : 'none';
          })
          .join('|');
        if (signature !== readySignature) {
          readySignature = signature;
          readySince = Date.now();
        }
        // React 页面刚挂载时节点还会被替换，连续稳定一小段时间后再写入。
        if (Date.now() - readySince >= 300) {
        return {
          status: 'ready',
          chapterNumberInput: usableNumberInput,
          titleInput: titleInput,
          contentEditor: contentEditor
        };
        }
      }
      await sleep(150);
    }
    return { status: 'missing' };
  }

  function navigationContext(element) {
    const container = element.closest('tr,li,article,section,[class*="book"],[class*="item"],[class*="card"]');
    return textOf(container || element.parentElement || element);
  }

  function findBookEditorNavigation() {
    const title = String(activePlan && activePlan.novelTitle || '').trim();
    const candidates = [];
    Array.from(document.querySelectorAll('a[href],button,[role="button"]')).forEach(function (element) {
      if (!isVisible(element) || !isEnabled(element) || element.closest('#' + ROOT_ID)) return;
      const href = element.getAttribute('href') || '';
      const text = textOf(element);
      const context = navigationContext(element);
      const routeLike = /(?:\/main\/writer\/|\/)\d+\/(?:publish|chapter-manage)(?:[\/?#]|$)/.test(href);
      const createRouteLike = /\/main\/writer\/(?:create|book\/create|book-manage\/create|novel\/create|new-book)(?:[\/?#]|$)/.test(href);
      const actionLike = /继续写作|开始写作|写作|章节管理|管理作品|进入作品/.test(text);
      const createActionLike = /创建小说|创建作品|新建作品/.test(text);
      const titleLike = title && (context.includes(title) || text.includes(title));
      if (!routeLike && !createRouteLike && !actionLike && !createActionLike && !titleLike) return;
      let score = 0;
      if (routeLike) score += 80;
      if (createRouteLike) score += 45;
      if (actionLike) score += 35;
      if (createActionLike) score += 45;
      if (titleLike) score += 160;
      if (context.length < 180) score += 5;
      candidates.push({ element: element, score: score });
    });
    candidates.sort(function (left, right) { return right.score - left.score; });
    if (!candidates.length) return null;
    if (!title && candidates.length > 1 && candidates[0].score === candidates[1].score) return null;
    return candidates[0].element;
  }

  function navigateToEditor(target) {
    target = target || findBookEditorNavigation();
    if (!target) return false;
    // 必须在 click 前记录。整页跳转会立即销毁当前 content script，
    // click 后再写 sessionStorage 在部分浏览器中永远不会执行。
    rememberRunAfterNavigation();
    const href = target.getAttribute('href') || '';
    setStatus(/\/main\/writer\/(?:create|book\/create|book-manage\/create|novel\/create|new-book)(?:[\/?#]|$)/.test(href || '')
      ? '正在打开番茄作品创建页'
      : '正在打开番茄作品的章节编辑页');
    const oldUrl = window.location.href;
    // 先保留番茄自己的 React 点击逻辑；部分入口需要它补齐作品参数，
    // 直接 location.assign 会导致点击后停在原页面。
    try {
      target.click();
    } catch (error) {
      // 下面的有效 href 兜底会继续处理。
    }
    window.setTimeout(function () {
      if (window.location.href !== oldUrl || !document.contains(target)) return;
      if (!href || /^(?:javascript:|#)/i.test(href)) {
        setStatus('番茄入口未完成跳转，请重新点击执行今日计划', true);
        return;
      }
      try {
        window.location.assign(new URL(href, oldUrl).href);
      } catch (error) {
        setStatus('番茄新建章节入口地址无效，请刷新番茄页面后重试', true);
      }
    }, 400);
    return true;
  }

  async function waitForBookEditorNavigation(timeout) {
    const deadline = Date.now() + (timeout || 15000);
    while (Date.now() < deadline) {
      if (stopRequested) return { status: 'stopped' };
      if (pageHasLoginPrompt()) return { status: 'auth' };
      if (pageHasVerificationPrompt()) return { status: 'verification' };
      const target = findBookEditorNavigation();
      if (target) return { status: 'ready', target: target };
      await sleep(250);
    }
    return { status: 'missing' };
  }

  async function ensureChapterEditor() {
    if (stopRequested) return { status: 'stopped' };
    if (!isAuthorCenterPage()) {
      rememberRunAfterNavigation();
      setStatus('正在打开番茄作家中心');
      window.location.assign(AUTHOR_CENTER_URL);
      return { status: 'navigating' };
    }

    if (isChapterEditorPage()) {
      return await waitForEditorElements(90000);
    }
    if (isNovelCreatePage()) {
      // 创建页可能要求用户先补充题材等资料。保留导航标记，
      // 用户完成创建后路由变化即可继续填入章节正文。
      rememberRunAfterNavigation();
      return prepareNovelCreatePage();
    }
    // 作品管理页不再等待编辑器字段；只等待“开始写作/章节管理”入口，
    // 入口一出现立即点击，避免用户点击后先空等 8 秒。
    const navigation = await waitForBookEditorNavigation(10000);
    if (navigation.status === 'auth' || navigation.status === 'verification' || navigation.status === 'stopped') {
      return navigation;
    }
    if (navigation.status === 'ready' && navigateToEditor(navigation.target)) {
      // 整页跳转时当前脚本会被销毁，新页面通过 sessionStorage + 后台任务接管；
      // 如果番茄使用 SPA 路由，当前脚本则继续等待并直接完成填写。
      const navigated = await waitForEditorElements(90000);
      if (navigated.status !== 'missing') clearRunAfterNavigation();
      return navigated;
    }
    clearRunAfterNavigation();
    return { status: 'missing' };
  }

  function rememberRunAfterNavigation() {
    try {
      sessionStorage.setItem(NAVIGATION_RUN_KEY, JSON.stringify({
        novelId: Number(activePlan && activePlan.novelId) || 0,
        createdAt: Date.now()
      }));
    } catch (error) {
      // Ignore storage restrictions on embedded pages.
    }
    sendRuntime('TOMATO_QUEUE_PLAN_RUN', {
      novelId: Number(activePlan && activePlan.novelId) || 0,
      triggeredBy: 'manual-navigation'
    });
  }

  function clearRunAfterNavigation() {
    try {
      sessionStorage.removeItem(NAVIGATION_RUN_KEY);
    } catch (error) {
      // Ignore storage restrictions on embedded pages.
    }
  }

  function takeRunAfterNavigation() {
    try {
      const raw = sessionStorage.getItem(NAVIGATION_RUN_KEY);
      if (!raw) return false;
      if (raw === '1') return true;
      const value = JSON.parse(raw);
      const valid = !value || !value.createdAt || Date.now() - Number(value.createdAt) < 15 * 60 * 1000;
      if (!valid) sessionStorage.removeItem(NAVIGATION_RUN_KEY);
      // Do not consume a valid marker here. A create-page flow can cross more
      // than one SPA route before the chapter editor mounts; clearing it on
      // the first route was the reason resumed jobs stopped before pasting.
      return valid;
    } catch (error) {
      return false;
    }
  }

  function scheduleRemoteRun(runId, delay) {
    if (!activePlan || isRunning || stopRequested) return;
    if (runId && scheduledRemoteRunId === runId) return;
    scheduledRemoteRunId = runId || ('local-' + Date.now());
    setStatus('页面已切换，正在加载章节编辑器');
    if (navigationResumeTimer) window.clearTimeout(navigationResumeTimer);
    navigationResumeTimer = window.setTimeout(function () {
      navigationResumeTimer = null;
      const currentRunId = scheduledRemoteRunId;
      scheduledRemoteRunId = null;
      executeDailyPlan().then(function (result) {
        const completed = result && (result.status === 'stopped'
          || result.status === 'prepared'
          || result.status === 'published'
          || result.status === 'complete');
        if (runId && completed) {
          sendRuntime('TOMATO_RUN_PLAN_ACK', {
            novelId: Number(activePlan && activePlan.novelId),
            runId: runId,
            completedAt: Date.now()
          });
        }
        return currentRunId;
      });
    }, delay || 250);
    renderPanel();
  }

  async function executeChapter(chapter) {
    if (stopRequested) return { status: 'stopped' };
    if (!activePlan || !chapter) return { status: 'none' };
    if (pageHasLoginPrompt()) {
      notifyLogin('番茄作家中心未登录，发布任务已暂停');
      return { status: 'auth' };
    }
    if (pageHasVerificationPrompt()) {
      notifyLogin('检测到验证码或安全验证，请完成验证后重新执行');
      return { status: 'verification' };
    }

    const editor = await ensureChapterEditor();
    if (stopRequested || editor.status === 'stopped') return { status: 'stopped' };
    if (editor.status === 'navigating') {
      rememberRunAfterNavigation();
      return { status: 'navigating' };
    }
    if (editor.status === 'auth') {
      notifyLogin('番茄作家中心未登录，发布任务已暂停');
      return { status: 'auth' };
    }
    if (editor.status === 'verification') {
      notifyLogin('检测到验证码或安全验证，请完成验证后重新执行');
      return { status: 'verification' };
    }
    if (editor.status === 'waiting-create') {
      return { status: editor.status };
    }
    if (editor.status !== 'ready') {
      const hint = '番茄章节编辑页还没有完全加载，未找到章节号、标题和正文输入框，任务已暂停，请保持页面打开后重试';
      setStatus(hint, true);
      await reportResult(chapter, 'failed', hint);
      return { status: 'failed' };
    }

    const publishChapter = prepareChapterForPublish(chapter);
    const chapterNumberInput = editor.chapterNumberInput;
    const titleInput = editor.titleInput;
    const contentEditor = editor.contentEditor;

    setStatus('正在填入第' + chapter.chapterNumber + '章，请保持当前页面打开');
    if (chapterNumberInput) {
      chapterNumberInput.scrollIntoView({ behavior: 'smooth', block: 'center' });
      setNativeValue(chapterNumberInput, String(chapter.chapterNumber));
      await randomDelay(120, 220);
      if (stopRequested) return { status: 'stopped' };
    }
    titleInput.scrollIntoView({ behavior: 'smooth', block: 'center' });
    setNativeValue(titleInput, formatPublishTitle(publishChapter.title, publishChapter.chapterNumber));
    await randomDelay(140, 240);
    if (stopRequested) return { status: 'stopped' };
    contentEditor.scrollIntoView({ behavior: 'smooth', block: 'center' });
    setNativeValue(contentEditor, normalizePublishContent(publishChapter.content));
    await randomDelay(180, 300);
    if (stopRequested) return { status: 'stopped' };

    preparedChapter = publishChapter;
    // Clear only after a real editor has received the chapter. Before this
    // point the marker must survive every creation and router transition.
    clearRunAfterNavigation();
    await reportResult(publishChapter, 'prepared', (chapterNumberInput ? '章节号、标题和正文' : '标题和正文') + '已填入，等待发布确认');
    const mode = activePlan.settings && activePlan.settings.mode === 'auto' ? 'auto' : 'manual';
    const publishButton = findNextButton() || findPublishButton();
    if (mode !== 'auto') {
      if (publishButton) markPublishButton(publishButton);
      setStatus(publishButton ? '已填入正文，请检查后点击“下一步”并完成发布确认' : '已填入正文，请在页面中完成发布确认');
      return { status: 'prepared' };
    }

    if (!publishButton) {
      setStatus('正文已填入，但未找到明确的发布按钮，请人工确认后提交', true);
      return { status: 'prepared' };
    }
    if (pageHasVerificationPrompt()) {
      notifyLogin('发布前检测到安全验证，自动提交已暂停');
      return { status: 'verification' };
    }

    const oldUrl = window.location.href;
    markPublishButton(publishButton);
    await sleep(650);
    if (stopRequested) return { status: 'stopped' };
    setStatus('正在进行发布前检查，请稍候');
    publishButton.click();

    const confirmDeadline = Date.now() + 30000;
    let confirmButton = null;
    while (Date.now() < confirmDeadline) {
      if (stopRequested) return { status: 'stopped' };
      if (pageHasLoginPrompt()) {
        notifyLogin('番茄作家中心登录状态已失效，自动提交已暂停');
        return { status: 'auth' };
      }
      if (pageHasVerificationPrompt()) {
        notifyLogin('发布前检测到安全验证，自动提交已暂停');
        return { status: 'verification' };
      }
      confirmButton = findPublishConfirmButton();
      if (confirmButton) break;
      if (window.location.href !== oldUrl && hasSuccessIndicator()) break;
      await sleep(450);
    }

    let finalActionClicked = false;
    if (confirmButton) {
      setStatus('正在提交第' + chapter.chapterNumber + '章');
      markPublishButton(confirmButton);
      await randomDelay(450, 850);
      if (stopRequested) return { status: 'stopped' };
      const confirmationUrl = window.location.href;
      confirmButton.click();
      finalActionClicked = true;
      const published = await waitForPublishSuccess(confirmationUrl, 18000);
      if (stopRequested) return { status: 'stopped' };
      if (published) {
        setStatus('第' + chapter.chapterNumber + '章发布成功');
        await reportResult(chapter, 'published', '已检测到番茄页面发布成功');
        preparedChapter = null;
        return { status: 'published' };
      }
    } else if (!hasSuccessIndicator()) {
      setStatus('发布确认弹窗未完成，已暂停自动任务，请人工检查页面', true);
      return { status: 'prepared' };
    }

    if (!finalActionClicked && hasSuccessIndicator()) {
      setStatus('第' + chapter.chapterNumber + '章发布成功');
      await reportResult(chapter, 'published', '已检测到番茄页面发布成功');
      preparedChapter = null;
      return { status: 'published' };
    }

    setStatus('未确认发布结果，已停止自动任务，请检查页面', true);
    return { status: 'prepared' };
  }

  async function executeNext() {
    if (isRunning) return;
    stopRequested = false;
    isRunning = true;
    renderPanel();
    try {
      if (!activePlan) {
        setStatus('正在重新读取发布计划，请稍候');
        await reloadPlanFromBackground();
        if (stopRequested) return;
        if (!activePlan) {
          setStatus('还没有读取到发布计划，请先在创作系统同步章节', true);
          return;
        }
      }
      const chapter = getSelectedPlanChapter();
      if (!chapter) {
        if (publishedToday(activePlan) >= Number(activePlan.settings && activePlan.settings.dailyLimit || 2)) {
          setStatus('今日发布数量已达到上限');
        } else {
          setStatus('当前范围没有待发布章节');
        }
        return;
      }

      const result = await executeChapter(chapter);
      if (result.status === 'stopped') setStatus('已停止操作。已经提交的章节请在番茄页面确认状态');
    } finally {
      isRunning = false;
      renderPanel();
    }
  }

  async function executeDailyPlan() {
    if (isRunning) {
      setStatus('上一个发布任务仍在执行，请稍候');
      return { status: 'busy' };
    }
    stopRequested = false;
    isRunning = true;
    renderPanel();
    try {
      if (!activePlan) {
        setStatus('正在重新读取发布计划，请稍候');
        await reloadPlanFromBackground();
        if (stopRequested) return { status: 'stopped' };
        if (!activePlan) {
          setStatus('还没有读取到发布计划，请先在创作系统同步章节', true);
          return { status: 'missing-plan' };
        }
      }

      const runId = String(Date.now()) + '-' + String(Math.random()).slice(2);
      if (activeRunId) return;
      activeRunId = runId;
      let lastResult = { status: 'none' };
      const limit = Math.max(1, Number(activePlan.settings && activePlan.settings.dailyLimit || 2));
      for (let index = 0; index < limit; index += 1) {
        if (stopRequested) {
          lastResult = { status: 'stopped' };
          break;
        }
        const chapter = getSelectedPlanChapter();
        if (!chapter) break;
        lastResult = await executeChapter(chapter);
        if (lastResult.status !== 'published') break;
        await sleep(1200);
      }
      if (stopRequested) {
        setStatus('已停止操作。已经提交的章节请在番茄页面确认状态');
        lastResult = { status: 'stopped' };
      }
      if (lastResult.status === 'published') lastResult = { status: 'complete' };
      return lastResult;
    } finally {
      isRunning = false;
      activeRunId = null;
      renderPanel();
    }
  }

  function applyStopRequest() {
    stopRequested = true;
    if (scheduledRunTimer) window.clearTimeout(scheduledRunTimer);
    if (navigationResumeTimer) window.clearTimeout(navigationResumeTimer);
    scheduledRunTimer = null;
    navigationResumeTimer = null;
    scheduledRemoteRunId = null;
    clearRunAfterNavigation();
    setStatus('已停止操作。已经提交的章节请在番茄页面确认状态');
    renderPanel();
  }

  function stopExecution() {
    applyStopRequest();
    sendRuntime('TOMATO_CANCEL_PLAN_RUN', {
      novelId: Number(activePlan && activePlan.novelId) || 0
    });
  }

  function createQueueRow(chapter, record) {
    const row = document.createElement('div');
    row.className = 'novel-tomato-queue-row';
    const number = document.createElement('span');
    number.className = 'novel-tomato-queue-number';
    number.textContent = '第' + chapter.chapterNumber + '章';
    const title = document.createElement('span');
    title.className = 'novel-tomato-queue-title';
    title.textContent = chapter.title || '未命名章节';
    title.title = title.textContent;
    const status = document.createElement('span');
    status.className = 'novel-tomato-queue-status';
    status.textContent = record && record.status === 'prepared' ? '已填入' : '待发布';
    row.appendChild(number);
    row.appendChild(title);
    row.appendChild(status);
    return row;
  }

  function renderPanel() {
    if (!panelRoot) return;
    const box = panelRoot.querySelector('[data-tomato-box]');
    if (!box) return;
    box.classList.toggle('is-collapsed', collapsed);
    const planTitle = panelRoot.querySelector('[data-tomato-plan-title]');
    const planMeta = panelRoot.querySelector('[data-tomato-plan-meta]');
    const count = panelRoot.querySelector('[data-tomato-count]');
    const queue = panelRoot.querySelector('[data-tomato-queue]');
    const nextButton = panelRoot.querySelector('[data-tomato-next]');
    const dailyButton = panelRoot.querySelector('[data-tomato-daily]');
    const stopButton = panelRoot.querySelector('[data-tomato-stop]');
    stopButton.hidden = !isRunning && !scheduledRunTimer && !navigationResumeTimer;

    if (!activePlan) {
      planTitle.textContent = '尚未同步小说';
      planMeta.textContent = '请在创作系统的“自动发布番茄”页面同步章节';
      count.textContent = '0';
      queue.replaceChildren();
      const empty = document.createElement('div');
      empty.className = 'novel-tomato-queue-empty';
      empty.textContent = '打开创作系统并同步发布计划';
      queue.appendChild(empty);
      // 计划握手可能比页面按钮渲染更慢，保留按钮可点击，
      // 点击时会主动重新向后台读取计划，不让用户遇到“看似卡死”。
      nextButton.disabled = isRunning;
      dailyButton.disabled = isRunning;
    } else {
      const queueChapters = chapterQueue(activePlan);
      const records = historyMap(activePlan);
      planTitle.textContent = activePlan.novelTitle || '未命名小说';
      const todayQueue = queueChapters.slice(0, Math.max(0, Number(activePlan.settings && activePlan.settings.dailyLimit || 2) - publishedToday(activePlan)));
      const todayRange = todayQueue.length
        ? '今日计划 第' + todayQueue[0].chapterNumber + ' - ' + todayQueue[todayQueue.length - 1].chapterNumber + '章'
        : '今日计划已完成';
      planMeta.textContent = todayRange + ' · 今日已发布 ' + publishedToday(activePlan) + '/' + (activePlan.settings && activePlan.settings.dailyLimit || 2);
      count.textContent = String(queueChapters.length);
      queue.replaceChildren();
      if (queueChapters.length === 0) {
        const empty = document.createElement('div');
        empty.className = 'novel-tomato-queue-empty';
        empty.textContent = '当前范围没有待发布章节';
        queue.appendChild(empty);
      } else {
        queueChapters.slice(0, 6).forEach(function (chapter) {
          queue.appendChild(createQueueRow(chapter, records.get(Number(chapter.chapterNumber))));
        });
      }
      const exhausted = publishedToday(activePlan) >= Number(activePlan.settings && activePlan.settings.dailyLimit || 2);
      nextButton.disabled = isRunning || exhausted || queueChapters.length === 0;
      dailyButton.disabled = isRunning || exhausted || queueChapters.length === 0;
    }
    const status = panelRoot.querySelector('[data-tomato-status]');
    if (status && !status.textContent) status.textContent = lastStatus;
    const mode = panelRoot.querySelector('[data-tomato-mode]');
    if (mode) mode.textContent = activePlan && activePlan.settings && activePlan.settings.mode === 'auto' ? '自动提交' : '人工确认';
  }

  function initPanel() {
    if (panelRoot || !document.body) return;
    panelRoot = document.createElement('div');
    panelRoot.id = ROOT_ID;
    panelRoot.innerHTML = '<section class="novel-tomato-box" data-tomato-box>' +
      '<header class="novel-tomato-header"><div class="novel-tomato-brand"><span class="novel-tomato-brand-mark">发</span><div><strong>番茄发布助手</strong><small>章节同步工作台</small></div></div><button type="button" class="novel-tomato-icon-button" data-tomato-collapse aria-label="收起面板">−</button></header>' +
      '<div class="novel-tomato-body"><div class="novel-tomato-plan"><div><strong data-tomato-plan-title>尚未同步小说</strong><span data-tomato-plan-meta>等待创作系统同步</span></div><span class="novel-tomato-online">已连接</span></div>' +
      '<div class="novel-tomato-summary"><div><span>待发布</span><strong data-tomato-count>0</strong></div><div><span>发布方式</span><strong data-tomato-mode>人工确认</strong></div></div>' +
      '<div class="novel-tomato-queue" data-tomato-queue></div>' +
      '<div class="novel-tomato-actions"><button type="button" data-tomato-next>填入下一章</button><button type="button" data-tomato-daily>执行今日计划</button><button type="button" data-tomato-stop hidden>停止操作</button></div>' +
      '<div class="novel-tomato-status" data-tomato-status></div>' +
      '<div class="novel-tomato-safe-note">遇到登录、验证码或页面变化会自动暂停</div></div>' +
      '</section>';
    document.body.appendChild(panelRoot);
    panelRoot.querySelector('[data-tomato-collapse]').addEventListener('click', function () {
      collapsed = !collapsed;
      renderPanel();
    });
    panelRoot.querySelector('[data-tomato-next]').addEventListener('click', executeNext);
    panelRoot.querySelector('[data-tomato-daily]').addEventListener('click', executeDailyPlan);
    panelRoot.querySelector('[data-tomato-stop]').addEventListener('click', stopExecution);
    renderPanel();
  }

  function watchManualPublishClick(event) {
    if (!preparedChapter || manualWatchRunning || isRunning) return;
    const target = event.target && event.target.closest ? event.target.closest('button,a,[role="button"]') : null;
    if (!target || target.closest('#' + ROOT_ID) || !isVisible(target)) return;
    const text = textOf(target);
    if (/^下一步$/.test(text)) {
      setStatus('已进入发布确认，请检查内容后完成提交');
      return;
    }
    const dialog = target.closest('[role="dialog"],.byte-modal-wrapper,.publish-modal-confirm');
    const isFinalAction = /^(提交|发布|确认发布|确认提交|提交审核|立即发布)$/.test(text)
      && (!dialog || /发布|提交|审核/.test(textOf(dialog)));
    if (!isFinalAction && !/发布本章|发布章节|提交审核|确认发布|^发布$/.test(text)) return;
    if (/发布作品|发布小说|新书/.test(text)) return;
    manualWatchRunning = true;
    setStatus('已检测到页面提交操作，正在等待番茄返回结果');
    const chapter = preparedChapter;
    const oldUrl = window.location.href;
    window.setTimeout(async function () {
      try {
        const success = await waitForPublishSuccess(oldUrl, 15000);
        if (success) {
          setStatus('第' + chapter.chapterNumber + '章发布成功');
          await reportResult(chapter, 'published', '检测到用户在番茄页面完成发布');
          preparedChapter = null;
        } else {
          setStatus('暂未检测到成功提示，保留为已填入状态');
        }
      } finally {
        manualWatchRunning = false;
      }
    }, 450);
  }

  function loadInitialPlan() {
    let navigationRun = null;
    try {
      const raw = sessionStorage.getItem(NAVIGATION_RUN_KEY);
      navigationRun = raw && raw !== '1' ? JSON.parse(raw) : null;
    } catch (error) {
      navigationRun = null;
    }
    sendRuntime('TOMATO_FANQIE_HELLO', {
      novelId: navigationRun && Number(navigationRun.novelId) > 0 ? Number(navigationRun.novelId) : 0
    }, function (response) {
      activePlan = response && response.plan ? response.plan : null;
      renderPanel();
      const shouldRun = takeRunAfterNavigation();
      const pendingRun = response && response.pendingRun;
      if (activePlan && (shouldRun || pendingRun)) {
        scheduleRemoteRun(pendingRun && pendingRun.runId, 250);
      }
    });
  }

  function reloadPlanFromBackground() {
    return new Promise(function (resolve) {
      sendRuntime('TOMATO_FANQIE_HELLO', {}, function (response) {
        if (response && response.plan) {
          activePlan = response.plan;
          renderPanel();
        }
        resolve(activePlan);
      });
    });
  }

  function watchRouteResume() {
    let lastUrl = window.location.href;
    window.setInterval(function () {
      const nextUrl = window.location.href;
      if (nextUrl === lastUrl) return;
      lastUrl = nextUrl;
      if (!isAuthorCenterPage() || !activePlan || !takeRunAfterNavigation()) return;
      scheduleRemoteRun(null, 250);
    }, 250);
  }

  try {
    chrome.runtime.onMessage.addListener(function (message) {
      if (!message) return;
      if (message.type === 'TOMATO_PLAN_AVAILABLE') {
        activePlan = message.plan || activePlan;
        setStatus('发布计划已更新');
        renderPanel();
      }
      if (message.type === 'TOMATO_RUN_PLAN') {
        stopRequested = false;
        if (message.plan) activePlan = message.plan;
        setStatus(message.triggeredBy === 'alarm' ? '定时任务已唤起，正在检查页面' : '开始执行发布计划');
        if (scheduledRunTimer) window.clearTimeout(scheduledRunTimer);
        scheduledRunTimer = window.setTimeout(function () {
          scheduledRunTimer = null;
          scheduleRemoteRun(message.runId || null, 250);
        }, 250);
      }
      if (message.type === 'TOMATO_STOP_PLAN_RUN') {
        if (!message.novelId || !activePlan || Number(activePlan.novelId) === Number(message.novelId)) {
          applyStopRequest();
        }
      }
    });
  } catch (error) {
    runtimeUnavailable = true;
  }

  function init() {
    if (!isAuthorCenterPage()) return;
    initPanel();
    loadInitialPlan();
    document.addEventListener('click', watchManualPublishClick, true);
    const observer = new MutationObserver(function () {
      if (!panelRoot) initPanel();
    });
    observer.observe(document.documentElement, { childList: true, subtree: true });
    sendRuntime('TOMATO_EXTENSION_HELLO', { page: PAGE_URL_HINT, version: VERSION });
    watchRouteResume();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
