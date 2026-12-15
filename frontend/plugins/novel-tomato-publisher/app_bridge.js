(function () {
  'use strict';

  if (window.__novelTomatoPublisherBridgeInstalled) return;
  window.__novelTomatoPublisherBridgeInstalled = true;

  const PAGE_SOURCE = 'novel-creation-system';
  const EXTENSION_SOURCE = 'tomato-publisher-extension';
  const ALLOWED_TYPES = new Set([
    'TOMATO_PUBLISHER_PAGE_HELLO',
    'TOMATO_PUBLISH_SYNC',
    'TOMATO_PUBLISH_SETTINGS',
    'TOMATO_PUBLISH_MARK',
    'TOMATO_PUBLISH_UNMARK'
  ]);
  let extensionContextInvalid = false;
  let unavailableNotified = false;

  function postToPage(type, payload) {
    window.postMessage({
      source: EXTENSION_SOURCE,
      type: type,
      payload: payload || {}
    }, '*');
  }

  function hasValidExtensionContext() {
    if (extensionContextInvalid) return false;
    try {
      return Boolean(chrome && chrome.runtime && chrome.runtime.id);
    } catch (error) {
      extensionContextInvalid = true;
      return false;
    }
  }

  function notifyUnavailable() {
    if (unavailableNotified) return;
    unavailableNotified = true;
    postToPage('TOMATO_EXTENSION_UNAVAILABLE', {
      message: '插件已重新加载，请刷新当前页面后重试'
    });
  }

  function forwardToBackground(data) {
    safeSendMessage({
      source: PAGE_SOURCE,
      type: data.type,
      payload: data.payload || {},
      pageUrl: window.location.href
    }, function (response) {
      if (!response) {
        postToPage('TOMATO_EXTENSION_ERROR', {
          message: '插件后台没有返回响应，请重新加载扩展并刷新页面'
        });
        return;
      }
      postToPage('TOMATO_EXTENSION_READY', {
        version: response && response.version ? response.version : ''
      });
      if (response.ok === false) {
        postToPage('TOMATO_EXTENSION_ERROR', {
          message: response.error || '插件处理请求失败'
        });
      }
      if (response && response.event) {
        postToPage(response.event.type, response.event.payload);
      }
    });
  }

  function safeSendMessage(message, callback) {
    // 扩展被重新加载后，旧页面中的桥接脚本无法继续访问 runtime。
    // 直接静默退出，避免控制台反复抛出 Extension context invalidated。
    if (!hasValidExtensionContext()) {
      notifyUnavailable();
      if (callback) callback(null);
      return;
    }
    try {
      chrome.runtime.sendMessage(message, function (response) {
        try {
          const runtimeError = chrome.runtime && chrome.runtime.lastError;
          if (runtimeError) {
            if (/context invalidated|receiving end does not exist/i.test(String(runtimeError.message || runtimeError))) {
              extensionContextInvalid = true;
              notifyUnavailable();
            }
            if (callback) callback(null);
            return;
          }
          if (!hasValidExtensionContext()) {
            notifyUnavailable();
            if (callback) callback(null);
            return;
          }
          if (callback) callback(response || null);
        } catch (error) {
          extensionContextInvalid = true;
          notifyUnavailable();
          if (callback) callback(null);
        }
      });
    } catch (error) {
      extensionContextInvalid = true;
      notifyUnavailable();
      if (callback) callback(null);
    }
  }

  function announceReady() {
    safeSendMessage({
      source: PAGE_SOURCE,
      type: 'TOMATO_EXTENSION_HELLO',
      pageUrl: window.location.href
    }, function (response) {
      postToPage('TOMATO_EXTENSION_READY', {
        version: response && response.version ? response.version : ''
      });
    });
  }

  function announceReadySoon() {
    announceReady();
    window.setTimeout(announceReady, 400);
    window.setTimeout(announceReady, 1500);
  }

  window.addEventListener('message', function (event) {
    if (event.source !== window || !event.data || event.data.source !== PAGE_SOURCE) {
      return;
    }
    if (!ALLOWED_TYPES.has(event.data.type)) {
      return;
    }
    forwardToBackground(event.data);
  });

  if (hasValidExtensionContext()) {
    try {
      chrome.runtime.onMessage.addListener(function (message) {
        if (!message || message.type !== 'TOMATO_EXTENSION_EVENT') return;
        postToPage(message.eventType, message.payload);
      });
    } catch (error) {
      extensionContextInvalid = true;
      notifyUnavailable();
    }
  }

  // 让页面打开、热更新或扩展重新加载后都能主动发现插件，不依赖首次握手时序。
  announceReadySoon();
})();
