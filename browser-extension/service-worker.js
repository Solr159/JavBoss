importScripts("settings-storage.js", "metadata-sites.js");

const {
  sites: metadataSites,
  byOrigin: officialSites,
  settingsKey: mirrorSettingsKey,
  parseURL,
  validateMirrors,
  loadMirrors,
} = JavBossMetadataSites;
const MIRROR_SCRIPT_PREFIX = "javboss-metadata-mirror-";
const PENDING_MIRROR_SAVE = "javboss:pending-mirror-save";
const PENDING_MIRROR_SAVE_TTL = 5 * 60 * 1000;
let mirrorChanges = Promise.resolve();
const RELAY_KEY_PREFIX = "javboss:browser-relay:";
const RELAY_SESSION_KEY_PREFIX = "javboss:browser-session:";
const JAVDB_ASSIST_KEY_PREFIX = "javboss:javdb-assist:";
const JAVDB_PENDING_KEY_PREFIX = "javboss:javdb-permission:";
const LEGACY_RELAY_KEY_PREFIX = "javboss:javbus-relay:";
const LEGACY_RELAY_SESSION_KEY_PREFIX = "javboss:javbus-session:";
const MAGNET_DOWNLOAD_SETTINGS_KEY = "javboss:magnet-download-settings";
const CONNECTION_SETTINGS_KEY = "javboss:connection-settings";
const CONNECTION_CHANGED_KEY = "javboss:connection-changed";
const OWNERSHIP_SETTINGS_KEY = "javboss:ownership-settings";
const storageReady = JavBossSettings.ready;

async function requirePrivateStorage() {
  if (!(await storageReady))
    throw new Error("无法访问扩展凭据存储，请重新加载扩展或更换浏览器");
}

const JAVDB_SETTINGS_KEY = "javboss:javdb-settings";

function relayKey(tabId) {
  return `${RELAY_KEY_PREFIX}${tabId}`;
}

function relaySessionKey(sessionId, origin) {
  return `${RELAY_SESSION_KEY_PREFIX}${sessionId}:${origin}`;
}

function javDBAssistKey(tabId) {
  return `${JAVDB_ASSIST_KEY_PREFIX}${tabId}`;
}

function officialMetadataURL(value) {
  const url = parseURL(String(value || ""));
  return url?.protocol === "https:" &&
    !url.username &&
    !url.password &&
    officialSites.has(url.origin)
    ? url
    : null;
}

function validJavDBURL(value) {
  const url = officialMetadataURL(value);
  if (url?.origin !== metadataSites.javdb.origin) return null;
  url.hash = "";
  return url;
}

function validAppJavDBURL(value) {
  const url = parseURL(String(value || ""));
  if (!url || !/^https?:$/.test(url.protocol) || url.username || url.password)
    return null;
  url.hash = "";
  return url;
}

function appJavDBHostPattern(origin) {
  const url = new URL(origin);
  // Host permissions cover all ports; the stored request still binds the exact origin.
  return `${url.protocol}//${url.hostname}/*`;
}

function hasAppJavDBAccess(origin) {
  return chrome.permissions.contains({
    origins: [appJavDBHostPattern(origin)],
  });
}

async function ensureJavDBAssistScript(origin) {
  if (origin === metadataSites.javdb.origin) return;
  await queueMirrorChange(async () => {
    const id = `javboss-javdb-assist-${encodeURIComponent(origin)}`;
    const scripts = await chrome.scripting.getRegisteredContentScripts();
    if (scripts.some((script) => script.id === id)) return;
    // Only assistance is enabled here. The destination does not become a
    // trusted scraping/ownership provider or change the extension's mirrors.
    await chrome.scripting.registerContentScripts([
      {
        id,
        matches: [appJavDBHostPattern(origin)],
        js: ["content/javdb-parser.js", "content/javdb-assist.js"],
        runAt: "document_start",
        persistAcrossSessions: false,
      },
    ]);
  });
}

async function startAppJavDBAssist(tabId, pending) {
  try {
    await ensureJavDBAssistScript(pending.origin);
    await chrome.storage.session.set({
      [javDBAssistKey(tabId)]: {
        ...pending.request,
        origin: pending.origin,
        useAppURL: true,
      },
    });
    await chrome.tabs.update(tabId, { url: pending.url });
  } catch {
    // A permission can be revoked between checking it and registering scripts.
    // Keep navigation usable and never leave a blank loading tab behind.
    await chrome.storage.session.remove(javDBAssistKey(tabId));
    await chrome.tabs.update(tabId, { url: pending.fallbackUrl });
  }
}

async function javDBPermissionRequest(sender) {
  if (
    sender.url !== chrome.runtime.getURL("assist-permission.html") ||
    !Number.isInteger(sender.tab?.id) ||
    (sender.frameId ?? 0) !== 0
  )
    return null;
  const key = `${JAVDB_PENDING_KEY_PREFIX}${sender.tab.id}`;
  const stored = await chrome.storage.session.get(key);
  return stored[key] || null;
}

async function getJavDBPermissionRequest(_message, sender) {
  const pending = await javDBPermissionRequest(sender);
  return pending
    ? {
        ok: true,
        origin: pending.origin,
        pattern: appJavDBHostPattern(pending.origin),
      }
    : { ok: false, error: "JavDB 跳转请求已失效，请从 JavBoss 重新打开。" };
}

async function continueJavDBPermissionRequest(message, sender) {
  const pending = await javDBPermissionRequest(sender);
  if (!pending)
    return {
      ok: false,
      error: "JavDB 跳转请求已失效，请从 JavBoss 重新打开。",
    };
  const tabId = sender.tab.id;
  if (
    message.granted === true &&
    (await hasAppJavDBAccess(pending.origin)) &&
    (await javDBAutoRedirectEnabled())
  ) {
    await startAppJavDBAssist(tabId, pending);
  } else {
    await chrome.tabs.update(tabId, { url: pending.fallbackUrl });
  }
  await chrome.storage.session.remove(`${JAVDB_PENDING_KEY_PREFIX}${tabId}`);
  return { ok: true };
}

function senderMetadataOrigin(sender) {
  const url = parseURL(sender.url);
  return url?.protocol === "https:" ? url.origin : "";
}

function hostPattern(origin) {
  return `${origin}/*`;
}

function hasMirrorAccess(origin) {
  return chrome.permissions.contains({ origins: [hostPattern(origin)] });
}

async function activeMirrors(mirrors) {
  const effective = mirrors ?? (await loadMirrors());
  const entries = await Promise.all(
    Object.entries(effective).map(async (entry) =>
      (await hasMirrorAccess(entry[1])) ? entry : null,
    ),
  );
  return Object.fromEntries(entries.filter(Boolean));
}

async function metadataSiteForOrigin(origin) {
  if (!origin) return "";
  const official = officialSites.get(origin);
  if (official) return official;
  const mirrors = await loadMirrors();
  const id = Object.keys(mirrors).find((site) => mirrors[site] === origin);
  return id && (await hasMirrorAccess(origin)) ? id : "";
}

function useMetadataOrigin(url, origin) {
  return `${origin}${url.pathname}${url.search}${url.hash}`;
}

async function syncMirrorScripts(mirrors) {
  const desired = Object.entries(mirrors).map(([id, origin]) => ({
    id: `${MIRROR_SCRIPT_PREFIX}${id}`,
    matches: [hostPattern(origin)],
    js: [
      `content/${id}-parser.js`,
      ...(id === "javdb" ? ["content/javdb-assist.js"] : []),
      "content/scrape-content.js",
      "content/jav-ownership.js",
    ],
    css: ["content/jav-ownership.css"],
    allFrames: true,
    runAt: id === "javdb" ? "document_start" : "document_idle",
  }));
  const current = (await chrome.scripting.getRegisteredContentScripts()).filter(
    ({ id }) => id.startsWith(MIRROR_SCRIPT_PREFIX),
  );
  const missing = desired.filter(
    (script) => !current.some(({ id }) => id === script.id),
  );
  const changed = desired.filter((script) =>
    current.some(
      ({ id, matches, js }) =>
        id === script.id &&
        (matches[0] !== script.matches[0] ||
          JSON.stringify(js) !== JSON.stringify(script.js)),
    ),
  );
  const removed = current.filter(
    (script) => !desired.some(({ id }) => id === script.id),
  );
  if (missing.length) await chrome.scripting.registerContentScripts(missing);
  if (changed.length) await chrome.scripting.updateContentScripts(changed);
  if (removed.length) {
    await chrome.scripting.unregisterContentScripts({
      ids: removed.map(({ id }) => id),
    });
  }
  return current
    .filter(
      ({ id, matches }) =>
        !desired.some(
          (script) => script.id === id && script.matches[0] === matches[0],
        ),
    )
    .map(({ matches }) => new URL(matches[0]).origin);
}

async function disableMirrorPages(origins) {
  if (!origins.length) return;
  // Chrome may withhold tab URLs as soon as a user revokes a host grant.
  const tabs = await chrome.tabs.query({});
  await Promise.allSettled(
    tabs.map(({ id }) =>
      chrome.tabs.sendMessage(id, {
        type: "JAVBOSS_MIRRORS_DISABLED",
        origins,
      }),
    ),
  );
}

function queueMirrorChange(operation) {
  const next = mirrorChanges.then(operation);
  mirrorChanges = next.catch(() => {});
  return next;
}

function restoreMirrorScripts() {
  void queueMirrorChange(async () => {
    const saved = await loadMirrors();
    const active = await activeMirrors(saved);
    const removed = await syncMirrorScripts(active);
    const revoked = Object.keys(saved).filter((id) => !active[id]);
    await disableMirrorPages([
      ...new Set([...removed, ...revoked.map((id) => saved[id])]),
    ]);
  }).catch(console.error);
}

async function applyMirrors(mirrors) {
  const allowed = await activeMirrors(mirrors);
  if (Object.keys(allowed).length !== Object.keys(mirrors).length) {
    return false;
  }
  const previous = await activeMirrors();
  let disabledOrigins;
  try {
    disabledOrigins = await syncMirrorScripts(allowed);
    await chrome.storage.local.set({ [mirrorSettingsKey]: mirrors });
  } catch (error) {
    await syncMirrorScripts(previous);
    throw error;
  }
  await disableMirrorPages(disabledOrigins).catch(console.error);
  return true;
}

async function saveMirrors(message, sender) {
  if (sender.url !== chrome.runtime.getURL("popup.html")) {
    return { ok: false, error: "invalid mirror settings sender" };
  }
  const requestId = validSessionID(message.requestId);
  const mirrors = validateMirrors(message.mirrors);
  return queueMirrorChange(async () => {
    if (await applyMirrors(mirrors)) {
      await chrome.storage.session.remove(PENDING_MIRROR_SAVE);
      return { ok: true };
    }
    if (!requestId) {
      return { ok: false, error: "需要允许访问镜像站点才能保存。" };
    }
    await chrome.storage.session.set({
      [PENDING_MIRROR_SAVE]: {
        requestId,
        mirrors,
        expiresAt: Date.now() + PENDING_MIRROR_SAVE_TTL,
      },
    });
    return { ok: true, pending: true };
  });
}

async function finishMirrorSave({ requestId, granted, addedOrigins }) {
  const stored = await chrome.storage.session.get(PENDING_MIRROR_SAVE);
  const pending = stored[PENDING_MIRROR_SAVE];
  if (!pending) return { ok: true };
  if (requestId && pending.requestId !== requestId) {
    return { ok: false, error: "镜像设置已有新的保存请求，请重新打开后查看。" };
  }
  if (pending.expiresAt <= Date.now() || granted === false) {
    await chrome.storage.session.remove(PENDING_MIRROR_SAVE);
    return { ok: false, error: "需要允许访问镜像站点才能保存。" };
  }
  if (
    addedOrigins &&
    !Object.values(pending.mirrors).some((origin) =>
      addedOrigins.includes(hostPattern(origin)),
    )
  )
    return { ok: true };
  if (!(await applyMirrors(pending.mirrors))) {
    return { ok: false, error: "需要允许访问镜像站点才能保存。" };
  }
  await chrome.storage.session.remove(PENDING_MIRROR_SAVE);
  return { ok: true };
}

async function finishMirrorSaveFromPopup(message, sender) {
  const requestId = validSessionID(message.requestId);
  if (!requestId || sender.url !== chrome.runtime.getURL("popup.html")) {
    return { ok: false, error: "invalid mirror settings sender" };
  }
  return queueMirrorChange(() =>
    finishMirrorSave({
      requestId,
      granted: message.granted === true,
    }),
  );
}

function onPermissionsAdded({ origins } = {}) {
  if (origins?.length) {
    void queueMirrorChange(() =>
      finishMirrorSave({ addedOrigins: origins }),
    ).catch(console.error);
  }
  restoreMirrorScripts();
}

function validSessionID(value) {
  const sessionId = String(value || "");
  return /^[a-zA-Z0-9_-]{8,128}$/.test(sessionId) ? sessionId : "";
}

function validMagnetURL(value) {
  const candidate = String(value || "").trim();
  if (!candidate || candidate.length > 16384) return "";
  try {
    const parsed = new URL(candidate);
    if (parsed.protocol !== "magnet:") return "";
    return parsed.searchParams
      .getAll("xt")
      .some((value) => value.toLowerCase().startsWith("urn:btih:"))
      ? candidate
      : "";
  } catch {
    return "";
  }
}

function normalizedServerURL(value) {
  const candidate = String(value || "").trim();
  if (!candidate) return "";
  try {
    const parsed = new URL(candidate);
    if (
      !["http:", "https:"].includes(parsed.protocol) ||
      !parsed.hostname ||
      parsed.username ||
      parsed.password
    ) {
      return "";
    }
    parsed.search = "";
    parsed.hash = "";
    parsed.pathname = parsed.pathname.replace(/\/+$/, "");
    return parsed.href.replace(/\/$/, "");
  } catch {
    return "";
  }
}

async function magnetDownloadSettings() {
  await requirePrivateStorage();
  const stored = await JavBossSettings.get([
    MAGNET_DOWNLOAD_SETTINGS_KEY,
    CONNECTION_SETTINGS_KEY,
  ]);
  const settings = stored[MAGNET_DOWNLOAD_SETTINGS_KEY];
  const connection = stored[CONNECTION_SETTINGS_KEY];
  const serverUrl = normalizedServerURL(connection?.serverUrl);
  return {
    enabled: settings?.enabled === true && Boolean(serverUrl),
    serverUrl,
    apiToken: String(connection?.apiToken || "").trim(),
  };
}

async function javDBAutoRedirectEnabled() {
  await requirePrivateStorage();
  const stored = await JavBossSettings.get(JAVDB_SETTINGS_KEY);
  return stored[JAVDB_SETTINGS_KEY]?.autoRedirect !== false;
}

async function lookupJavOwnership(message, sender) {
  const origin = senderMetadataOrigin(sender);
  if (
    !Number.isInteger(sender.tab?.id) ||
    (sender.frameId ?? 0) !== 0 ||
    !(await metadataSiteForOrigin(origin))
  ) {
    return {
      ok: false,
      enabled: false,
      error: "invalid ownership request origin",
    };
  }
  const codes = message?.codes;
  if (
    !Array.isArray(codes) ||
    codes.length === 0 ||
    codes.length > 200 ||
    codes.some(
      (code) =>
        typeof code !== "string" ||
        code.length > 128 ||
        !/^[a-zA-Z0-9][a-zA-Z0-9 ._-]*$/.test(code),
    )
  ) {
    return { ok: false, error: "invalid movie codes" };
  }
  await requirePrivateStorage();
  const stored = await JavBossSettings.get([
    CONNECTION_SETTINGS_KEY,
    OWNERSHIP_SETTINGS_KEY,
  ]);
  if (stored[OWNERSHIP_SETTINGS_KEY]?.enabled === false) {
    return { ok: true, enabled: false, items: [] };
  }
  const connection = stored[CONNECTION_SETTINGS_KEY];
  const serverUrl = normalizedServerURL(connection?.serverUrl);
  const token = String(connection?.apiToken || "").trim();
  if (!serverUrl || !/^jbe_[A-Za-z0-9_-]{43}$/.test(token)) {
    return {
      ok: false,
      error: "请在 JavBoss 助手连接设置中填写 Server 地址和 API 令牌",
    };
  }
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 10000);
  try {
    const response = await fetch(
      new URL("extension/jav/ownership", `${serverUrl}/`).href,
      {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Authorization: `Bearer ${token}`,
        },
        credentials: "omit",
        redirect: "error",
        signal: controller.signal,
        body: JSON.stringify({ codes: [...new Set(codes)] }),
      },
    );
    if (response.status === 401) {
      return { ok: false, error: "API 令牌无效或已过期，请更新扩展连接设置" };
    }
    if (!response.ok) {
      return {
        ok: false,
        error: `查询失败（HTTP ${response.status}），请检查 JavBoss 版本和连接设置`,
      };
    }
    const payload = await response.json();
    const statuses = new Map();
    if (Array.isArray(payload?.items)) {
      for (const item of payload.items) {
        if (
          typeof item?.code === "string" &&
          typeof item?.owned === "boolean"
        ) {
          statuses.set(item.code, item.owned);
        }
      }
    }
    if (codes.some((code) => !statuses.has(code))) {
      return { ok: false, error: "拥有状态响应无效，请检查 JavBoss 版本" };
    }
    return {
      ok: true,
      items: [...new Set(codes)].map((code) => ({
        code,
        owned: statuses.get(code),
      })),
    };
  } catch {
    return { ok: false, error: "无法查询拥有状态，请检查 JavBoss 连接后重试" };
  } finally {
    clearTimeout(timeout);
  }
}

async function submitMagnetDownload(message) {
  const magnetUrl = validMagnetURL(message?.magnetUrl);
  if (!magnetUrl) return { ok: false, error: "invalid magnet link" };
  const settings = await magnetDownloadSettings();
  if (!settings.enabled) {
    return {
      ok: false,
      error: "请先在扩展中填写 JavBoss Server 地址并启用磁力下载",
    };
  }
  const token = settings.apiToken;
  if (!/^jbe_[A-Za-z0-9_-]{43}$/.test(token)) {
    return {
      ok: false,
      error:
        "请先在 JavBoss 全局设置的安全页面创建 API 令牌，并在扩展中保存 Token",
    };
  }
  const downloadUrl = new URL("extension/downloads", `${settings.serverUrl}/`)
    .href;

  const response = await fetch(downloadUrl, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    credentials: "omit",
    redirect: "error",
    body: JSON.stringify({ magnet_url: magnetUrl }),
  });
  let payload = {};
  try {
    payload = await response.json();
  } catch {
    // Error responses from an unavailable or stale server may not be JSON.
  }
  if (response.status === 401) {
    return {
      ok: false,
      error:
        "API 令牌无效或已过期，请在 JavBoss 中创建或重新生成 API 令牌，再更新扩展 Token",
    };
  }
  if (!response.ok) {
    return {
      ok: false,
      error: String(
        payload?.error_zh ||
          payload?.error_en ||
          `JavBoss returned HTTP ${response.status}`,
      ),
    };
  }
  return { ok: true };
}

function validJavDBAssistRequest(value) {
  const target = String(value?.target || "").trim();
  const code = String(value?.code || "").trim();
  const name = String(value?.name || "").trim();
  if (
    !["movie", "idol", "series", "studio"].includes(target) ||
    !code ||
    code.length > 128 ||
    name.length > 256
  ) {
    return null;
  }
  return { target, code, name };
}

function isExtensionBridgeSender(sender) {
  return sender.url === chrome.runtime.getURL("bridge.html");
}

function placeTabAfterSender(createProperties, sender) {
  if (Number.isInteger(sender.tab?.windowId)) {
    createProperties.windowId = sender.tab.windowId;
  }
  if (Number.isInteger(sender.tab?.index) && sender.tab.index >= 0) {
    createProperties.index = sender.tab.index + 1;
  }
}

async function openRelayTab(message, sender) {
  const url = officialMetadataURL(message?.url);
  const sessionId = validSessionID(message?.sessionId);
  if (!url || !sessionId || !isExtensionBridgeSender(sender)) {
    return { ok: false, error: "invalid relay request" };
  }
  await mirrorChanges;
  const mirrors = await activeMirrors();
  const site = officialSites.get(url.origin);
  const origin = mirrors[site] || url.origin;

  const createProperties = {
    url: "about:blank",
    active: true,
  };
  placeTabAfterSender(createProperties, sender);
  const relayTab = await chrome.tabs.create(createProperties);
  const relayTabId = relayTab?.id;
  if (!Number.isInteger(relayTabId)) {
    return { ok: false, error: "failed to create metadata tab" };
  }

  await chrome.storage.session.set({
    [relayKey(relayTabId)]: { sessionId, origin },
    [relaySessionKey(sessionId, origin)]: { sessionId, site },
  });
  await chrome.tabs.update(relayTabId, { url: useMetadataOrigin(url, origin) });
  return { ok: true };
}

async function openJavDBAssistTab(message, sender) {
  const request = validJavDBAssistRequest(message?.request);
  const sessionId = validSessionID(message?.sessionId);
  const useAppURL = message?.useAppURL === true;
  const validateURL = useAppURL ? validAppJavDBURL : validJavDBURL;
  const url = validateURL(message?.url);
  const fallbackUrl = validateURL(message?.fallbackUrl) || url;
  if (
    useAppURL &&
    ((message.url && !url) ||
      (message.fallbackUrl && !validateURL(message.fallbackUrl)))
  ) {
    return { ok: false, error: "invalid JavDB destination" };
  }
  if (!fallbackUrl || !sessionId || !isExtensionBridgeSender(sender)) {
    return { ok: false, error: "invalid JavDB assist request" };
  }

  await mirrorChanges;
  if (useAppURL && url && url.origin !== fallbackUrl.origin) {
    return { ok: false, error: "JavDB destinations must use the same origin" };
  }
  const javdb = useAppURL
    ? fallbackUrl.origin
    : (await activeMirrors()).javdb || metadataSites.javdb.origin;
  if (!url || !request || !(await javDBAutoRedirectEnabled())) {
    const createProperties = {
      url: useMetadataOrigin(fallbackUrl, javdb),
      active: true,
    };
    placeTabAfterSender(createProperties, sender);
    await chrome.tabs.create(createProperties);
    return { ok: true };
  }

  // Activate a controlled white page immediately. The assist state is stored
  // before this tab is sent to JavDB, avoiding both a state race and the
  // browser-dependent color of about:blank.
  const createProperties = {
    url: chrome.runtime.getURL("assist-loading.html"),
    active: true,
  };
  placeTabAfterSender(createProperties, sender);
  const assistTab = await chrome.tabs.create(createProperties);
  const assistTabId = assistTab?.id;
  if (!Number.isInteger(assistTabId)) {
    return { ok: false, error: "failed to create JavDB tab" };
  }

  if (useAppURL) {
    const pending = {
      origin: javdb,
      url: url.href,
      fallbackUrl: fallbackUrl.href,
      request,
    };
    if (!(await hasAppJavDBAccess(javdb))) {
      await chrome.storage.session.set({
        [`${JAVDB_PENDING_KEY_PREFIX}${assistTabId}`]: pending,
      });
      await chrome.tabs.update(assistTabId, {
        url: chrome.runtime.getURL("assist-permission.html"),
      });
    } else {
      await startAppJavDBAssist(assistTabId, pending);
    }
    return { ok: true };
  }

  await chrome.storage.session.set({
    [javDBAssistKey(assistTabId)]: { ...request, origin: javdb },
  });
  await chrome.tabs.update(assistTabId, { url: useMetadataOrigin(url, javdb) });
  return { ok: true };
}

async function javDBAssistForSender(sender) {
  const tabId = sender.tab?.id;
  if (!Number.isInteger(tabId) || (sender.frameId ?? 0) !== 0) return null;
  const key = javDBAssistKey(tabId);
  const stored = await chrome.storage.session.get(key);
  const origin = validAppJavDBURL(sender.url)?.origin;
  if (
    stored[key]?.origin !== origin ||
    (stored[key]?.useAppURL
      ? !(await hasAppJavDBAccess(origin))
      : (await metadataSiteForOrigin(origin)) !== "javdb")
  ) {
    return null;
  }
  return validJavDBAssistRequest(stored[key]);
}

async function getJavDBAssist(_message, sender) {
  return { ok: true, request: await javDBAssistForSender(sender) };
}

async function clearJavDBAssist(_message, sender) {
  if (await javDBAssistForSender(sender)) {
    await chrome.storage.session.remove(javDBAssistKey(sender.tab.id));
  }
  return { ok: true };
}

async function completeJavDBAssist(_message, sender) {
  const tabId = sender.tab?.id;
  if (!Number.isInteger(tabId)) {
    return { ok: false, error: "missing JavDB tab" };
  }

  const key = javDBAssistKey(tabId);
  if (!(await javDBAssistForSender(sender))) {
    return { ok: false, error: "JavDB assistance has expired" };
  }

  await chrome.storage.session.remove(key);
  await chrome.tabs.update(tabId, { active: true });
  return { ok: true };
}

async function isRelayTab(message, sender) {
  const tabId = sender.tab?.id;
  const origin = senderMetadataOrigin(sender);
  if (!Number.isInteger(tabId)) return { ok: true, relay: false };
  const site = await metadataSiteForOrigin(origin);
  if (!site) {
    return { ok: true, relay: false };
  }
  const key = relayKey(tabId);
  const stored = await chrome.storage.session.get(key);
  const currentSessionId = validSessionID(stored[key]?.sessionId);
  if (currentSessionId) {
    if (stored[key].origin !== origin) return { ok: true, relay: false };
    const sessionKey = relaySessionKey(currentSessionId, origin);
    const active = await chrome.storage.session.get(sessionKey);
    if (active[sessionKey]?.site === site) {
      return { ok: true, relay: true, sessionId: currentSessionId };
    }
    await chrome.storage.session.remove(key);
  }

  const inheritedSessionId = validSessionID(message?.sessionId);
  if (!inheritedSessionId) return { ok: true, relay: false };
  const sessionKey = relaySessionKey(inheritedSessionId, origin);
  const active = await chrome.storage.session.get(sessionKey);
  if (active[sessionKey]?.site !== site) {
    return { ok: true, relay: false };
  }
  await chrome.storage.session.set({
    [key]: { sessionId: inheritedSessionId, origin },
  });
  return { ok: true, relay: true, sessionId: inheritedSessionId };
}

async function invalidateRelaySession(sessionId) {
  const validID = validSessionID(sessionId);
  if (!validID) return;
  const stored = await chrome.storage.session.get(null);
  const keys = [];
  const tabIds = [];
  for (const [key, value] of Object.entries(stored)) {
    if (value?.sessionId !== validID) continue;
    if (key.startsWith(RELAY_SESSION_KEY_PREFIX)) keys.push(key);
    if (!key.startsWith(RELAY_KEY_PREFIX)) continue;
    keys.push(key);
    const tabId = Number.parseInt(key.slice(RELAY_KEY_PREFIX.length), 10);
    if (Number.isInteger(tabId)) tabIds.push(tabId);
  }
  await chrome.storage.session.remove(keys);
  await Promise.all(
    tabIds.map((tabId) =>
      chrome.tabs
        .sendMessage(
          tabId,
          { type: "JAVBOSS_SCRAPE_DISABLE_RELAY" },
          { frameId: 0 },
        )
        .catch(() => {}),
    ),
  );
}

async function relayMetadata(message, sender) {
  const relayTabId = sender.tab?.id;
  if (!Number.isInteger(relayTabId))
    return { ok: false, error: "missing sender tab" };

  const key = relayKey(relayTabId);
  const stored = await chrome.storage.session.get(key);
  const relay = stored[key];
  const origin = senderMetadataOrigin(sender);
  if (relay?.origin !== origin) {
    return { ok: false, error: "this page was not opened from JavBoss" };
  }
  const site = await metadataSiteForOrigin(origin);
  if (!site)
    return { ok: false, error: "the metadata site is no longer enabled" };
  const sessionKey = relaySessionKey(relay.sessionId, origin);
  const active = await chrome.storage.session.get(sessionKey);
  if (active[sessionKey]?.site !== site) {
    await chrome.storage.session.remove(key);
    return { ok: false, error: "the JavBoss scrape session has expired" };
  }

  try {
    const response = await chrome.runtime.sendMessage({
      type: "JAVBOSS_SCRAPE_BRIDGE_METADATA",
      sessionId: relay.sessionId,
      payload: message?.payload,
    });
    if (!response?.ok)
      throw new Error("matching extension bridge was not found");
  } catch {
    await invalidateRelaySession(relay.sessionId);
    return {
      ok: false,
      error: "the JavBoss extension bridge is no longer open",
    };
  }
  return { ok: true };
}

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  let operation;
  if (message?.type === "JAVBOSS_SAVE_MIRRORS") {
    operation = saveMirrors(message, sender);
  } else if (message?.type === "JAVBOSS_FINISH_MIRROR_SAVE") {
    operation = finishMirrorSaveFromPopup(message, sender);
  } else if (message?.type === "JAVBOSS_SCRAPE_OPEN_RELAY") {
    operation = openRelayTab(message, sender);
  } else if (message?.type === "JAVBOSS_SCRAPE_IS_RELAY") {
    operation = isRelayTab(message, sender);
  } else if (message?.type === "JAVBOSS_SCRAPE_SUBMIT_RELAY") {
    operation = relayMetadata(message, sender);
  } else if (message?.type === "JAVBOSS_JAVDB_OPEN_ASSIST") {
    operation = openJavDBAssistTab(message, sender);
  } else if (message?.type === "JAVBOSS_JAVDB_GET_ASSIST") {
    operation = getJavDBAssist(message, sender);
  } else if (message?.type === "JAVBOSS_JAVDB_GET_PERMISSION_REQUEST") {
    operation = getJavDBPermissionRequest(message, sender);
  } else if (message?.type === "JAVBOSS_JAVDB_CONTINUE_PERMISSION_REQUEST") {
    operation = continueJavDBPermissionRequest(message, sender);
  } else if (message?.type === "JAVBOSS_JAVDB_CLEAR_ASSIST") {
    operation = clearJavDBAssist(message, sender);
  } else if (message?.type === "JAVBOSS_JAVDB_COMPLETE_ASSIST") {
    operation = completeJavDBAssist(message, sender);
  } else if (message?.type === "JAVBOSS_MAGNET_SETTINGS") {
    operation = magnetDownloadSettings().then(({ enabled }) => ({ enabled }));
  } else if (message?.type === "JAVBOSS_DOWNLOAD_MAGNET") {
    operation = submitMagnetDownload(message);
  } else if (message?.type === "JAVBOSS_JAV_OWNERSHIP") {
    operation = lookupJavOwnership(message, sender);
  } else {
    return false;
  }

  operation.then(sendResponse).catch((error) => {
    sendResponse({
      ok: false,
      error: String(error?.message || error || "extension error"),
    });
  });
  return true;
});

chrome.tabs.onRemoved.addListener((tabId) => {
  chrome.storage.session
    .remove([
      relayKey(tabId),
      javDBAssistKey(tabId),
      `${JAVDB_PENDING_KEY_PREFIX}${tabId}`,
    ])
    .catch(() => {});
});

chrome.runtime.onInstalled.addListener(() => {
  restoreMirrorScripts();
  chrome.storage.session
    .get(null)
    .then((stored) =>
      chrome.storage.session.remove(
        Object.keys(stored).filter(
          (key) =>
            key.startsWith(RELAY_KEY_PREFIX) ||
            key.startsWith(RELAY_SESSION_KEY_PREFIX) ||
            key.startsWith(JAVDB_ASSIST_KEY_PREFIX) ||
            key.startsWith(JAVDB_PENDING_KEY_PREFIX) ||
            key.startsWith(LEGACY_RELAY_KEY_PREFIX) ||
            key.startsWith(LEGACY_RELAY_SESSION_KEY_PREFIX),
        ),
      ),
    )
    .catch(() => {});
});

chrome.runtime.onStartup.addListener(restoreMirrorScripts);
chrome.permissions.onAdded.addListener(onPermissionsAdded);
chrome.permissions.onRemoved.addListener(restoreMirrorScripts);

// Content scripts receive flags and refresh notifications, never credentials.
chrome.storage.onChanged.addListener((changes, areaName) => {
  if (
    areaName === "local" &&
    (changes[CONNECTION_CHANGED_KEY] || changes[OWNERSHIP_SETTINGS_KEY])
  ) {
    const message = changes[OWNERSHIP_SETTINGS_KEY]
      ? {
          type: "JAVBOSS_OWNERSHIP_SETTINGS_CHANGED",
          enabled: changes[OWNERSHIP_SETTINGS_KEY].newValue?.enabled !== false,
        }
      : { type: "JAVBOSS_JAV_OWNERSHIP_REFRESH" };
    void (async () => {
      const origins = [
        ...officialSites.keys(),
        ...Object.values(await activeMirrors()),
      ];
      const tabs = await chrome.tabs.query({ url: origins.map(hostPattern) });
      await Promise.allSettled(
        tabs.map((tab) => chrome.tabs.sendMessage(tab.id, message)),
      );
    })().catch(() => {});
  }
  if (
    areaName !== "local" ||
    (!changes[MAGNET_DOWNLOAD_SETTINGS_KEY] && !changes[CONNECTION_CHANGED_KEY])
  )
    return;
  magnetDownloadSettings()
    .then(async ({ enabled }) => {
      const tabs = await chrome.tabs.query({});
      await Promise.allSettled(
        tabs.map((tab) =>
          chrome.tabs.sendMessage(tab.id, {
            type: "JAVBOSS_MAGNET_SETTINGS_CHANGED",
            enabled,
          }),
        ),
      );
    })
    .catch(() => {});
});
