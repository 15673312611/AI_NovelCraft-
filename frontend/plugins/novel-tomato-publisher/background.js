(function () {
  'use strict';

  const VERSION = '1.3.3';
  const PLANS_KEY = 'tomatoPublisherPlans';
  const PENDING_RUNS_KEY = 'tomatoPublisherPendingRuns';
  const ALARM_PREFIX = 'tomato-publisher-plan-';
  const RETRY_ALARM_PREFIX = 'tomato-publisher-retry-';
  const RUN_DISPATCH_TTL = 120000;
  const AUTHOR_CENTER_URL = 'https://fanqienovel.com/main/writer/book-manage';
  const FANQIE_URLS = [
    'https://fanqienovel.com/*',
    'https://writer.fanqienovel.com/*',
    'https://author.fanqienovel.com/*'
  ];
  let dispatchInFlight = null;

  function nowIso() {
    return new Date().toISOString();
  }

  function asPositiveNumber(value, fallback) {
    const number = Number(value);
    return Number.isFinite(number) && number > 0 ? number : fallback;
  }

  function normalizeSettings(settings) {
    const fromChapter = Math.floor(Math.max(1, asPositiveNumber(settings && settings.fromChapter, 1)));
    const toChapter = Math.floor(Math.max(fromChapter, asPositiveNumber(settings && settings.toChapter, fromChapter)));
    const dailyLimit = Math.floor(Math.min(20, Math.max(1, asPositiveNumber(settings && settings.dailyLimit, 2))));
    const scheduleTime = String((settings && settings.scheduleTime) || '');
    return {
      fromChapter: fromChapter,
      toChapter: toChapter,
      dailyLimit: dailyLimit,
      mode: settings && settings.mode === 'auto' ? 'auto' : 'manual',
      scheduleEnabled: Boolean(settings && settings.scheduleEnabled),
      scheduleTime: /^(?:[01]\d|2[0-3]):[0-5]\d$/.test(scheduleTime)
        ? scheduleTime
        : '09:00'
    };
  }

  function normalizeHistory(history) {
    if (!Array.isArray(history)) {
      return [];
    }
    return history.map(function (item) {
      const chapterNumber = asPositiveNumber(item && item.chapterNumber, 0);
      if (!chapterNumber) {
        return null;
      }
      const status = item && item.status === 'published'
        ? 'published'
        : item && item.status === 'failed'
          ? 'failed'
          : 'prepared';
      return {
        chapterNumber: chapterNumber,
        title: String((item && item.title) || ('第' + chapterNumber + '章')),
        status: status,
        updatedAt: String((item && item.updatedAt) || nowIso()),
        message: item && item.message ? String(item.message) : ''
      };
    }).filter(Boolean).sort(function (a, b) {
      return b.chapterNumber - a.chapterNumber;
    });
  }

  function mergeHistory(previous, next) {
    const records = new Map();
    normalizeHistory(previous).forEach(function (item) {
      records.set(item.chapterNumber, item);
    });
    normalizeHistory(next).forEach(function (item) {
      records.set(item.chapterNumber, item);
    });
    return Array.from(records.values()).sort(function (a, b) {
      return b.chapterNumber - a.chapterNumber;
    });
  }

  function normalizeChapters(chapters) {
    if (!Array.isArray(chapters)) {
      return [];
    }
    return chapters.map(function (chapter) {
      const chapterNumber = asPositiveNumber(chapter && chapter.chapterNumber, 0);
      if (!chapterNumber) {
        return null;
      }
      return {
        id: asPositiveNumber(chapter.id, 0),
        chapterNumber: chapterNumber,
        title: String(chapter.title || ('第' + chapterNumber + '章')),
        content: String(chapter.content || ''),
        wordCount: asPositiveNumber(chapter.wordCount, String(chapter.content || '').replace(/\s+/g, '').length)
      };
    }).filter(function (chapter) {
      return chapter && chapter.content.trim();
    });
  }

  function mergeChapters(previous, next) {
    const chapters = new Map();
    normalizeChapters(previous).forEach(function (chapter) {
      chapters.set(chapter.chapterNumber, chapter);
    });
    normalizeChapters(next).forEach(function (chapter) {
      chapters.set(chapter.chapterNumber, chapter);
    });
    return Array.from(chapters.values()).sort(function (a, b) {
      return a.chapterNumber - b.chapterNumber;
    });
  }

  function normalizePlan(payload, previous) {
    const incoming = payload || {};
    const old = previous || {};
    const novelId = asPositiveNumber(incoming.novelId, asPositiveNumber(old.novelId, 0));
    if (!novelId) {
      throw new Error('缺少小说 ID');
    }
    return {
      novelId: novelId,
      novelTitle: String(incoming.novelTitle || old.novelTitle || '未命名小说'),
      settings: normalizeSettings(incoming.settings || old.settings),
      chapters: mergeChapters(old.chapters, incoming.chapters),
      selectedChapterNumbers: Array.isArray(incoming.selectedChapterNumbers)
        ? incoming.selectedChapterNumbers.map(Number).filter(function (number) { return Number.isFinite(number) && number > 0; })
        : Array.isArray(old.selectedChapterNumbers) ? old.selectedChapterNumbers : [],
      history: mergeHistory(old.history, incoming.history),
      appTabId: Number.isInteger(incoming.appTabId) ? incoming.appTabId : old.appTabId,
      updatedAt: String(incoming.syncedAt || nowIso())
    };
  }

  async function getPlans() {
    const data = await chrome.storage.local.get(PLANS_KEY);
    return data[PLANS_KEY] || {};
  }

  async function savePlans(plans) {
    await chrome.storage.local.set({ [PLANS_KEY]: plans });
  }

  async function getPendingRuns() {
    const data = await chrome.storage.local.get(PENDING_RUNS_KEY);
    return data[PENDING_RUNS_KEY] || {};
  }

  async function savePendingRuns(runs) {
    await chrome.storage.local.set({ [PENDING_RUNS_KEY]: runs });
  }

  function alarmName(novelId) {
    return ALARM_PREFIX + String(novelId);
  }

  function retryAlarmName(novelId) {
    return RETRY_ALARM_PREFIX + String(novelId);
  }

  function nextScheduleTimestamp(scheduleTime, now) {
    const parts = String(scheduleTime || '09:00').split(':').map(Number);
    const providedTime = now instanceof Date ? now.getTime() : Number(now);
    const referenceTime = Number.isFinite(providedTime) ? providedTime : Date.now();
    const target = new Date(referenceTime);
    target.setHours(
      Number.isFinite(parts[0]) ? parts[0] : 9,
      Number.isFinite(parts[1]) ? parts[1] : 0,
      0,
      0,
    );
    if (target.getTime() <= referenceTime + 1500) {
      target.setDate(target.getDate() + 1);
    }
    return target.getTime();
  }

  async function schedulePlan(plan) {
    const name = alarmName(plan.novelId);
    await chrome.alarms.clear(name);
    await chrome.alarms.clear(retryAlarmName(plan.novelId));
    if (!plan.settings.scheduleEnabled) {
      return;
    }
    await chrome.alarms.create(name, {
      when: nextScheduleTimestamp(plan.settings.scheduleTime)
    });
  }

  function sendAppEvent(tabId, eventType, payload) {
    if (!Number.isInteger(tabId)) {
      return;
    }
    chrome.tabs.sendMessage(tabId, {
      type: 'TOMATO_EXTENSION_EVENT',
      eventType: eventType,
      payload: payload || {}
    }).catch(function () {
      // The app tab may have been closed or reloaded.
    });
  }

  async function broadcastFanqie(message) {
    const tabs = await chrome.tabs.query({ url: FANQIE_URLS });
    await Promise.all(tabs.map(function (tab) {
      if (!Number.isInteger(tab.id)) {
        return Promise.resolve();
      }
      return chrome.tabs.sendMessage(tab.id, message).catch(function () {});
    }));
  }

  async function injectAppBridgeIntoExistingTabs() {
    const tabs = await chrome.tabs.query({ url: ['http://*/*writing-studio*', 'https://*/*writing-studio*'] });
    await Promise.all(tabs.map(function (tab) {
      if (!Number.isInteger(tab.id)) return Promise.resolve();
      return chrome.scripting.executeScript({
        target: { tabId: tab.id },
        files: ['app_bridge.js']
      }).catch(function () {});
    }));
  }

  async function ensureFanqieContentScript(tabId) {
    if (!Number.isInteger(tabId)) return false;
    try {
      await chrome.scripting.executeScript({
        target: { tabId: tabId },
        files: ['fanqie_content.js']
      });
      await chrome.scripting.insertCSS({
        target: { tabId: tabId },
        files: ['fanqie_content.css']
      });
      return true;
    } catch (error) {
      return false;
    }
  }

  function isFanqieAuthorTab(tab) {
    return Boolean(tab && typeof tab.url === 'string' && /fanqienovel\.com\/main\/writer/.test(tab.url));
  }

  async function findFanqieTab(preferredTabId) {
    if (Number.isInteger(preferredTabId)) {
      try {
        const preferred = await chrome.tabs.get(preferredTabId);
        if (isFanqieAuthorTab(preferred)) {
          return preferred;
        }
      } catch (error) {
        // The preferred tab may have been closed between events.
      }
    }

    const tabs = await chrome.tabs.query({ url: FANQIE_URLS });
    return tabs.find(isFanqieAuthorTab) || null;
  }

  async function queuePlanRun(novelId, triggeredBy) {
    const runs = await getPendingRuns();
    runs[String(novelId)] = {
      novelId: Number(novelId),
      triggeredBy: triggeredBy || 'manual',
      requestedAt: nowIso(),
      runId: String(Date.now()) + '-' + Math.random().toString(36).slice(2),
      dispatchedAt: 0,
      targetTabId: 0
    };
    await savePendingRuns(runs);
  }

  async function dispatchPendingRunsInternal(preferredTabId) {
    const pendingRuns = await getPendingRuns();
    const plans = await getPlans();
    let changed = false;

    for (const key of Object.keys(pendingRuns)) {
      const plan = plans[key];
      if (!plan) {
        delete pendingRuns[key];
        changed = true;
        continue;
      }

      const pending = pendingRuns[key];
      let target = await findFanqieTab(preferredTabId);
      if (!target) {
        target = await chrome.tabs.create({
          url: AUTHOR_CENTER_URL,
          // 用户在创作系统手动点击同步/执行时，直接展示番茄页，
          // 让执行过程可见；定时任务仍保持后台执行。
          active: pending.triggeredBy !== 'alarm'
        });
      } else if (pending.triggeredBy !== 'alarm') {
        await chrome.tabs.update(target.id, { active: true });
      }
      if (!target || !Number.isInteger(target.id)) {
        continue;
      }

      await ensureFanqieContentScript(target.id);

      const dispatchedAt = Number(pending.dispatchedAt || 0);
      if (pending.targetTabId === target.id && dispatchedAt && Date.now() - dispatchedAt < RUN_DISPATCH_TTL) {
        continue;
      }

      try {
        await chrome.tabs.sendMessage(target.id, {
          type: 'TOMATO_RUN_PLAN',
          novelId: Number(plan.novelId),
          plan: plan,
          runId: pending.runId,
          version: VERSION,
          triggeredBy: pending.triggeredBy || 'alarm'
        });
        pending.dispatchedAt = Date.now();
        pending.targetTabId = target.id;
        changed = true;
      } catch (error) {
        // Keep the request until the content script reports that the page is ready.
        await chrome.alarms.create(retryAlarmName(plan.novelId), {
          delayInMinutes: 1
        });
      }
    }

    if (changed) {
      await savePendingRuns(pendingRuns);
    }
  }

  function dispatchPendingRuns(preferredTabId) {
    if (dispatchInFlight) {
      return dispatchInFlight;
    }

    const currentRun = dispatchPendingRunsInternal(preferredTabId);
    dispatchInFlight = currentRun;
    currentRun.then(
      function () {
        if (dispatchInFlight === currentRun) dispatchInFlight = null;
      },
      function () {
        if (dispatchInFlight === currentRun) dispatchInFlight = null;
      },
    );
    return currentRun;
  }

  function responseEvent(type, payload) {
    return { event: { type: type, payload: payload || {} } };
  }

  async function updatePlanHistory(novelId, record) {
    const plans = await getPlans();
    const key = String(novelId);
    const plan = plans[key];
    if (!plan) {
      return null;
    }
    plan.history = mergeHistory(plan.history, [record]);
    plan.updatedAt = nowIso();
    plans[key] = plan;
    await savePlans(plans);
    return plan;
  }

  async function handleMessage(message, sender) {
    const type = message && message.type;
    const payload = (message && message.payload) || {};
    const senderTabId = sender && sender.tab && sender.tab.id;

    if (type === 'TOMATO_PUBLISHER_PAGE_HELLO') {
      const novelId = asPositiveNumber(payload.novelId, 0);
      const plans = await getPlans();
      const plan = novelId ? plans[String(novelId)] : null;
      if (plan && Number.isInteger(senderTabId)) {
        plan.appTabId = senderTabId;
        plans[String(novelId)] = plan;
        await savePlans(plans);
      }
      return responseEvent('TOMATO_EXTENSION_STATE', {
        version: VERSION,
        connected: true,
        results: plan ? plan.history : []
      });
    }

    if (type === 'TOMATO_PUBLISH_SYNC') {
      const novelId = asPositiveNumber(payload.novelId, 0);
      const plans = await getPlans();
      const key = String(novelId);
      const plan = normalizePlan(Object.assign({}, payload, { appTabId: senderTabId }), plans[key]);
      plans[key] = plan;
      await savePlans(plans);
      await schedulePlan(plan);
      await broadcastFanqie({ type: 'TOMATO_PLAN_AVAILABLE', plan: plan, version: VERSION });
      // 创作系统点击“同步并执行”后，之前只保存计划，必须再到番茄页点一次。
      // 同步完成即明确创建一次待执行任务，由后台负责打开/唤醒番茄页面。
      await queuePlanRun(plan.novelId, payload.triggeredBy || 'sync');
      await dispatchPendingRuns();
      return responseEvent('TOMATO_EXTENSION_SYNC_ACK', {
        version: VERSION,
        message: '发布计划已同步，正在打开番茄作家中心执行',
        results: plan.history
      });
    }

    if (type === 'TOMATO_PUBLISH_SETTINGS') {
      const novelId = asPositiveNumber(payload.novelId, 0);
      const plans = await getPlans();
      const key = String(novelId);
      const previous = plans[key] || { novelId: novelId, chapters: [], history: [] };
      const plan = normalizePlan(Object.assign({}, previous, payload, { appTabId: senderTabId }), previous);
      plans[key] = plan;
      await savePlans(plans);
      await schedulePlan(plan);
      await broadcastFanqie({ type: 'TOMATO_PLAN_AVAILABLE', plan: plan, version: VERSION });
      return responseEvent('TOMATO_EXTENSION_SETTINGS_ACK', {
        version: VERSION,
        message: '发布设置已同步到插件',
        results: plan.history
      });
    }

    if (type === 'TOMATO_PUBLISH_MARK') {
      const novelId = asPositiveNumber(payload.novelId, 0);
      const plans = await getPlans();
      const key = String(novelId);
      const plan = plans[key];
      if (!plan) {
        return responseEvent('TOMATO_EXTENSION_SYNC_ACK', { message: '插件中还没有该小说的计划' });
      }
      plan.history = mergeHistory(plan.history, normalizeHistory(payload.results).map(function (item) {
        return Object.assign({}, item, { status: 'published', updatedAt: nowIso() });
      }));
      plan.updatedAt = nowIso();
      plans[key] = plan;
      await savePlans(plans);
      await broadcastFanqie({ type: 'TOMATO_PLAN_AVAILABLE', plan: plan, version: VERSION });
      return responseEvent('TOMATO_EXTENSION_SYNC_ACK', { message: '已同步手动标记结果', results: plan.history });
    }

    if (type === 'TOMATO_PUBLISH_UNMARK') {
      const novelId = asPositiveNumber(payload.novelId, 0);
      const plans = await getPlans();
      const plan = plans[String(novelId)];
      if (plan) {
        plan.history = normalizeHistory(plan.history).filter(function (item) {
          return item.chapterNumber !== Number(payload.chapterNumber);
        });
        plan.updatedAt = nowIso();
        await savePlans(plans);
        await broadcastFanqie({ type: 'TOMATO_PLAN_AVAILABLE', plan: plan, version: VERSION });
      }
      return responseEvent('TOMATO_EXTENSION_SYNC_ACK', { message: '已恢复为待发布' });
    }

    if (type === 'TOMATO_EXTENSION_HELLO') {
      return { version: VERSION };
    }

    if (type === 'TOMATO_FANQIE_HELLO') {
      const requestedNovelId = asPositiveNumber(payload.novelId, 0);
      const plans = await getPlans();
      const all = Object.values(plans).sort(function (a, b) {
        return String(b.updatedAt || '').localeCompare(String(a.updatedAt || ''));
      });
      const selectedPlan = requestedNovelId
        ? plans[String(requestedNovelId)]
        : all[0] || null;
      const pendingRuns = await getPendingRuns();
      if (Number.isInteger(senderTabId)) {
        await dispatchPendingRuns(senderTabId);
      }
      return {
        version: VERSION,
        plan: selectedPlan || null,
        pendingRun: selectedPlan && pendingRuns[String(selectedPlan.novelId)]
          ? pendingRuns[String(selectedPlan.novelId)]
          : null
      };
    }

    if (type === 'TOMATO_QUEUE_PLAN_RUN') {
      const novelId = asPositiveNumber(payload.novelId, 0);
      if (novelId) {
        await queuePlanRun(novelId, payload.triggeredBy || 'manual-navigation');
      }
      // 这里只保存待执行状态，不立即向当前页面再次派发，避免导航前启动第二个执行循环。
      return { ok: true, queued: Boolean(novelId), version: VERSION };
    }

    if (type === 'TOMATO_CANCEL_PLAN_RUN') {
      const novelId = asPositiveNumber(payload.novelId, 0);
      if (novelId) {
        const runs = await getPendingRuns();
        delete runs[String(novelId)];
        await savePendingRuns(runs);
        await chrome.alarms.clear(retryAlarmName(novelId));
        await broadcastFanqie({ type: 'TOMATO_STOP_PLAN_RUN', novelId: novelId });
      }
      return { ok: true, cancelled: Boolean(novelId), version: VERSION };
    }

    if (type === 'TOMATO_RUN_PLAN_ACK') {
      const novelId = asPositiveNumber(payload.novelId, 0);
      const runId = String(payload.runId || '');
      const runs = await getPendingRuns();
      const pending = runs[String(novelId)];
      // 页面路由切换时，旧页面和新页面可能先后生成两个 runId；
      // 只要该小说已经完成一次实际填写，就清掉同小说的过期待执行任务，
      // 防止稍后重复填写。
      if (pending && (runId ? pending.runId === runId || Boolean(payload.completedAt) : true)) {
        delete runs[String(novelId)];
        await savePendingRuns(runs);
      }
      return { ok: true, acknowledged: Boolean(pending) };
    }

    if (type === 'TOMATO_FANQIE_RESULT') {
      const result = Object.assign({}, payload, { updatedAt: payload.updatedAt || nowIso() });
      const plan = await updatePlanHistory(payload.novelId, result);
      if (plan) {
        sendAppEvent(plan.appTabId, 'TOMATO_PUBLISH_RESULT', result);
        await broadcastFanqie({ type: 'TOMATO_PLAN_AVAILABLE', plan: plan, version: VERSION });
      }
      return { ok: true, plan: plan };
    }

    if (type === 'TOMATO_FANQIE_AUTH_REQUIRED') {
      const novelId = asPositiveNumber(payload.novelId, 0);
      const plans = await getPlans();
      const plan = plans[String(novelId)];
      if (plan) {
        sendAppEvent(plan.appTabId, 'TOMATO_AUTH_REQUIRED', {
          message: payload.message || '请先登录番茄作家中心'
        });
      }
      return { ok: true };
    }

    return null;
  }

  chrome.runtime.onMessage.addListener(function (message, sender, sendResponse) {
    handleMessage(message, sender).then(function (response) {
      sendResponse(response || { ok: true });
    }).catch(function (error) {
      sendResponse({ ok: false, error: error && error.message ? error.message : '插件请求失败' });
    });
    return true;
  });

  chrome.alarms.onAlarm.addListener(async function (alarm) {
    const isRetry = alarm.name.startsWith(RETRY_ALARM_PREFIX);
    const isPlanAlarm = alarm.name.startsWith(ALARM_PREFIX);
    if (!isRetry && !isPlanAlarm) {
      return;
    }

    const prefix = isRetry ? RETRY_ALARM_PREFIX : ALARM_PREFIX;
    const novelId = Number(alarm.name.slice(prefix.length));
    const plans = await getPlans();
    const plan = plans[String(novelId)];
    if (!plan) {
      return;
    }

    if (isPlanAlarm) {
      await schedulePlan(plan);
      await queuePlanRun(novelId, 'alarm');
    }
    await dispatchPendingRuns();
  });

  chrome.tabs.onUpdated.addListener(function (tabId, changeInfo) {
    if (changeInfo.status === 'complete') {
      chrome.tabs.get(tabId).then(function (tab) {
        if (!isFanqieAuthorTab(tab)) return null;
        return ensureFanqieContentScript(tabId).then(function () {
          return dispatchPendingRuns(tabId);
        });
      }).catch(function () {});
    }
  });

  chrome.runtime.onStartup.addListener(async function () {
    const plans = await getPlans();
    await Promise.all(Object.values(plans).map(function (plan) {
      return schedulePlan(plan);
    }));
    await dispatchPendingRuns();
    await injectAppBridgeIntoExistingTabs();
  });

  chrome.runtime.onInstalled.addListener(async function () {
    const plans = await getPlans();
    await Promise.all(Object.values(plans).map(function (plan) {
      return schedulePlan(plan);
    }));
    await dispatchPendingRuns();
    await injectAppBridgeIntoExistingTabs();
  });

})();
