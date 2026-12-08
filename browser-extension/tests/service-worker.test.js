const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const source = fs.readFileSync(
  path.join(__dirname, "..", "service-worker.js"),
  "utf8",
);
const metadataSitesSource = fs.readFileSync(
  path.join(__dirname, "..", "metadata-sites.js"),
  "utf8",
);

const RELAY_PREFIX = "javboss:browser-relay:";
const SESSION_PREFIX = "javboss:browser-session:";
const JAVDB_ASSIST_PREFIX = "javboss:javdb-assist:";
const TEST_TOKEN = "jbe_" + "a".repeat(43);
const SESSION_ID = "test-session-1234";

function plain(value) {
  return JSON.parse(JSON.stringify(value));
}

function createHarness(options = {}) {
  const data = new Map([
    [
      `${RELAY_PREFIX}1`,
      { sessionId: SESSION_ID, origin: "https://www.javbus.com" },
    ],
    [
      `${SESSION_PREFIX}${SESSION_ID}:https://www.javbus.com`,
      { sessionId: SESSION_ID, site: "javbus" },
    ],
  ]);
  const settingsData = new Map();
  if (options.mirrors)
    settingsData.set("javboss:metadata-mirrors", options.mirrors);
  const mirrorPermissions = new Set(options.mirrorPermissions);
  const registered = new Map();
  settingsData.set(
    "javboss:connection-settings",
    options.connectionSettings || {},
  );
  if (options.magnetSettings) {
    settingsData.set(
      "javboss:magnet-download-settings",
      options.magnetSettings,
    );
  }
  if (options.javDBSettings) {
    settingsData.set("javboss:javdb-settings", options.javDBSettings);
  }
  if (options.ownershipSettings) {
    settingsData.set("javboss:ownership-settings", options.ownershipSettings);
  }
  const listeners = {};
  const sentMessages = [];
  const createdTabs = [];
  const updatedTabs = [];
  const fetchCalls = [];
  const tabQueries = [];

  const sessionStorage = {
    async get(keys) {
      if (keys === null) return Object.fromEntries(data);
      const requested = Array.isArray(keys) ? keys : [keys];
      return Object.fromEntries(
        requested
          .filter((key) => data.has(key))
          .map((key) => [key, data.get(key)]),
      );
    },
    async set(values) {
      for (const [key, value] of Object.entries(values)) data.set(key, value);
    },
    async remove(keys) {
      for (const key of Array.isArray(keys) ? keys : [keys]) data.delete(key);
    },
  };

  const localStorage = {
    async get(keys) {
      const requested = Array.isArray(keys) ? keys : [keys];
      return Object.fromEntries(
        requested
          .filter((key) => settingsData.has(key))
          .map((key) => [key, settingsData.get(key)]),
      );
    },
    async set(values) {
      for (const [key, value] of Object.entries(values))
        settingsData.set(key, value);
    },
  };

  const chrome = {
    runtime: {
      onMessage: { addListener: (listener) => (listeners.message = listener) },
      onInstalled: {
        addListener: (listener) => (listeners.installed = listener),
      },
      onStartup: { addListener: (listener) => (listeners.startup = listener) },
      getURL: (resourcePath) =>
        `chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/${resourcePath}`,
      sendMessage: async () => ({ ok: true }),
    },
    permissions: {
      contains: async ({ origins }) =>
        origins.every(
          (origin) =>
            origin === "https://javdb.com/*" || mirrorPermissions.has(origin),
        ),
      onAdded: {
        addListener: (listener) => (listeners.permissionsAdded = listener),
      },
      onRemoved: {
        addListener: (listener) => (listeners.permissionsRemoved = listener),
      },
    },
    scripting: {
      getRegisteredContentScripts: async () => [...registered.values()],
      async registerContentScripts(scripts) {
        if (options.registrationFailure)
          throw new Error("host permission revoked");
        for (const script of scripts) registered.set(script.id, script);
      },
      async updateContentScripts(scripts) {
        for (const script of scripts) registered.set(script.id, script);
      },
      async unregisterContentScripts({ ids }) {
        for (const id of ids) registered.delete(id);
      },
    },
    storage: {
      local: localStorage,
      session: sessionStorage,
      onChanged: {
        addListener: (listener) => {
          listeners.storage = listener;
        },
      },
    },
    tabs: {
      query: async (query) => {
        tabQueries.push(query);
        return [{ id: 2 }];
      },
      create: async (properties) => {
        createdTabs.push(properties);
        return { id: 10 };
      },
      update: async (tabId, properties) => {
        updatedTabs.push({ tabId, properties });
      },
      remove: async () => {},
      sendMessage: async (tabId, message) => {
        sentMessages.push({ tabId, message });
        return { ok: true };
      },
      onRemoved: { addListener: (listener) => (listeners.removed = listener) },
    },
  };

  const fetch = async (url, init) => {
    fetchCalls.push({ url, options: init });
    if (options.fetchFailure) throw new Error("network failure");
    return {
      ok: !options.responseStatus || options.responseStatus < 400,
      status: options.responseStatus || 201,
      json: async () => options.responsePayload || {},
    };
  };

  const context = vm.createContext({
    chrome,
    importScripts(...files) {
      assert.deepEqual(files, ["settings-storage.js", "metadata-sites.js"]);
      vm.runInContext(metadataSitesSource, context);
    },
    JavBossSettings: {
      ready: Promise.resolve(!options.privateStorageFailure),
      get: localStorage.get,
    },
    fetch,
    URL,
    AbortController,
    setTimeout,
    clearTimeout,
  });
  vm.runInContext(source, context);

  async function send(message, tab) {
    return new Promise((resolve) => {
      const keepChannelOpen = listeners.message(
        message,
        { tab, url: tab.url },
        resolve,
      );
      assert.equal(keepChannelOpen, true);
    });
  }

  return {
    settingsData,
    createdTabs,
    data,
    fetchCalls,
    tabQueries,
    listeners,
    mirrorPermissions,
    registered,
    send,
    sentMessages,
    updatedTabs,
  };
}

test("a clicked magnet link is submitted to the configured JavBoss server", async () => {
  const harness = createHarness({
    connectionSettings: {
      serverUrl: "https://192.168.1.20:17654/javboss",
      apiToken: TEST_TOKEN,
    },
    magnetSettings: {
      enabled: true,
      serverUrl: "https://192.168.1.20:17654/javboss",
    },
  });
  const magnetUrl =
    "magnet:?xt=urn:btih:0123456789ABCDEF0123456789ABCDEF01234567&dn=Test";
  const response = await harness.send(
    { type: "JAVBOSS_DOWNLOAD_MAGNET", magnetUrl },
    { id: 2, url: "https://www.javbus.com/ABC-123" },
  );

  assert.deepEqual(plain(response), { ok: true });
  assert.equal(harness.fetchCalls.length, 1);
  assert.equal(
    harness.fetchCalls[0].url,
    "https://192.168.1.20:17654/javboss/extension/downloads",
  );
  assert.equal(harness.fetchCalls[0].options.method, "POST");
  assert.equal(
    harness.fetchCalls[0].options.headers.Authorization,
    `Bearer ${TEST_TOKEN}`,
  );
  assert.equal(harness.fetchCalls[0].options.credentials, "omit");
  assert.equal(harness.fetchCalls[0].options.redirect, "error");
  assert.deepEqual(JSON.parse(harness.fetchCalls[0].options.body), {
    magnet_url: magnetUrl,
  });
});

test("magnet submission is rejected until it is manually enabled", async () => {
  const harness = createHarness({
    magnetSettings: { enabled: false },
    connectionSettings: {
      serverUrl: "http://127.0.0.1:17654",
      apiToken: TEST_TOKEN,
    },
  });
  const response = await harness.send(
    {
      type: "JAVBOSS_DOWNLOAD_MAGNET",
      magnetUrl: "magnet:?xt=urn:btih:0123456789ABCDEF0123456789ABCDEF01234567",
    },
    { id: 2, url: "https://www.javbus.com/ABC-123" },
  );

  assert.deepEqual(plain(response), {
    ok: false,
    error: "请先在扩展中填写 JavBoss Server 地址并启用磁力下载",
  });
  assert.equal(harness.fetchCalls.length, 0);
});

test("a non-magnet URL is rejected without contacting JavBoss", async () => {
  const harness = createHarness();
  const response = await harness.send(
    { type: "JAVBOSS_DOWNLOAD_MAGNET", magnetUrl: "https://example.com/file" },
    { id: 2, url: "https://www.javbus.com/ABC-123" },
  );

  assert.deepEqual(plain(response), {
    ok: false,
    error: "invalid magnet link",
  });
  assert.equal(harness.fetchCalls.length, 0);
});

test("a manually created tab cannot inherit from its opener", async () => {
  const harness = createHarness();
  const response = await harness.send(
    { type: "JAVBOSS_SCRAPE_IS_RELAY", sessionId: "" },
    { id: 2, openerTabId: 1, url: "https://www.javbus.com/ABC-123" },
  );

  assert.deepEqual(plain(response), { ok: true, relay: false });
  assert.equal(harness.data.has(`${RELAY_PREFIX}2`), false);
});

test("all scrape providers open immediately after the sender tab", async () => {
  const urls = [
    "https://www.javbus.com/search/OFJE-282",
    "https://www.javlibrary.com/tw/vl_searchbyid.php?keyword=OFJE-282",
    "https://javdb.com/search?q=OFJE-282&f=all",
    "https://avsox.shop/tw/search/030919_047",
  ];

  for (const url of urls) {
    const harness = createHarness();
    const response = await harness.send(
      {
        type: "JAVBOSS_SCRAPE_OPEN_RELAY",
        sessionId: SESSION_ID,
        url,
      },
      {
        id: 1,
        index: 3,
        windowId: 5,
        url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/bridge.html",
      },
    );

    assert.deepEqual(plain(response), { ok: true });
    assert.deepEqual(plain(harness.createdTabs), [
      {
        url: "about:blank",
        active: true,
        index: 4,
        windowId: 5,
      },
    ]);
    assert.deepEqual(plain(harness.updatedTabs), [
      { tabId: 10, properties: { url } },
    ]);
  }
});

test("the bridge can open an allowed JavLibrary URL", async () => {
  const harness = createHarness();
  const response = await harness.send(
    {
      type: "JAVBOSS_SCRAPE_OPEN_RELAY",
      sessionId: SESSION_ID,
      url: "https://www.javlibrary.com/tw/vl_searchbyid.php?keyword=OFJE-282",
    },
    {
      id: 1,
      windowId: 5,
      url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/bridge.html",
    },
  );

  assert.deepEqual(plain(response), { ok: true });
  assert.deepEqual(plain(harness.data.get(`${RELAY_PREFIX}10`)), {
    sessionId: SESSION_ID,
    origin: "https://www.javlibrary.com",
  });
});

test("the bridge can open an allowed JavDB search URL", async () => {
  const harness = createHarness();
  const response = await harness.send(
    {
      type: "JAVBOSS_SCRAPE_OPEN_RELAY",
      sessionId: SESSION_ID,
      url: "https://javdb.com/search?q=OFJE-282&f=all",
    },
    {
      id: 1,
      windowId: 5,
      url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/bridge.html",
    },
  );

  assert.deepEqual(plain(response), { ok: true });
  assert.deepEqual(plain(harness.data.get(`${RELAY_PREFIX}10`)), {
    sessionId: SESSION_ID,
    origin: "https://javdb.com",
  });
});

test("the bridge opens JavDB assistance with clean URLs and temporary state", async () => {
  const harness = createHarness();
  const request = {
    target: "idol",
    code: "ADN-429",
    name: "岬ななみ",
  };
  const response = await harness.send(
    {
      type: "JAVBOSS_JAVDB_OPEN_ASSIST",
      sessionId: SESSION_ID,
      url: "https://javdb.com/search?q=ADN-429&f=all#legacy-marker",
      request,
    },
    {
      id: 1,
      index: 3,
      windowId: 5,
      url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/bridge.html",
    },
  );

  assert.deepEqual(plain(response), { ok: true });
  assert.deepEqual(plain(harness.data.get(`${JAVDB_ASSIST_PREFIX}10`)), {
    ...request,
    origin: "https://javdb.com",
  });
  assert.deepEqual(plain(harness.createdTabs), [
    {
      url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/assist-loading.html",
      active: true,
      index: 4,
      windowId: 5,
    },
  ]);
  assert.deepEqual(plain(harness.updatedTabs), [
    {
      tabId: 10,
      properties: { url: "https://javdb.com/search?q=ADN-429&f=all" },
    },
  ]);

  const stored = await harness.send(
    { type: "JAVBOSS_JAVDB_GET_ASSIST" },
    { id: 10, url: "https://javdb.com/search?q=ADN-429&f=all" },
  );
  assert.deepEqual(plain(stored), { ok: true, request });

  assert.deepEqual(
    plain(
      await harness.send(
        { type: "JAVBOSS_JAVDB_COMPLETE_ASSIST" },
        { id: 10, url: "https://javdb.com/actors/QNen" },
      ),
    ),
    { ok: true },
  );
  assert.equal(harness.data.has(`${JAVDB_ASSIST_PREFIX}10`), false);
  assert.deepEqual(plain(harness.updatedTabs.at(-1)), {
    tabId: 10,
    properties: { active: true },
  });
});

test("disabled JavDB auto redirect uses every original fallback search", async () => {
  const cases = [
    {
      request: { target: "movie", code: "ADN-429" },
      fallbackUrl: "https://javdb.com/search?q=ADN-429&f=all",
    },
    {
      request: { target: "idol", code: "ADN-429", name: "岬ななみ" },
      fallbackUrl:
        "https://javdb.com/search?f=actor&q=%E5%B2%AC%E3%81%AA%E3%81%AA%E3%81%BF",
    },
    {
      request: { target: "studio", code: "ADN-429", name: "S1 NO.1 STYLE" },
      fallbackUrl: "https://javdb.com/search?f=maker&q=S1%20NO.1%20STYLE",
    },
    {
      request: { target: "series", code: "ADN-429", name: "絶対的美少女" },
      fallbackUrl:
        "https://javdb.com/search?f=series&q=%E7%B5%B6%E5%AF%BE%E7%9A%84%E7%BE%8E%E5%B0%91%E5%A5%B3",
    },
  ];

  for (const current of cases) {
    const harness = createHarness({
      javDBSettings: { autoRedirect: false },
    });
    const response = await harness.send(
      {
        type: "JAVBOSS_JAVDB_OPEN_ASSIST",
        sessionId: SESSION_ID,
        url: "https://javdb.com/search?q=ADN-429&f=all#assist-marker",
        fallbackUrl: `${current.fallbackUrl}#fallback-marker`,
        request: current.request,
      },
      {
        id: 1,
        index: 3,
        windowId: 5,
        url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/bridge.html",
      },
    );

    assert.deepEqual(plain(response), { ok: true });
    assert.deepEqual(plain(harness.createdTabs), [
      {
        url: current.fallbackUrl,
        active: true,
        index: 4,
        windowId: 5,
      },
    ]);
    assert.equal(harness.data.has(`${JAVDB_ASSIST_PREFIX}10`), false);
    assert.deepEqual(plain(harness.updatedTabs), []);
  }
});

test("an ordinary JavDB tab cannot activate itself through assistance", async () => {
  const harness = createHarness();
  const response = await harness.send(
    { type: "JAVBOSS_JAVDB_COMPLETE_ASSIST" },
    { id: 25, url: "https://javdb.com/v/kKdRm" },
  );

  assert.deepEqual(plain(response), {
    ok: false,
    error: "JavDB assistance has expired",
  });
  assert.deepEqual(plain(harness.updatedTabs), []);
});

test("the bridge can open an allowed AVSOX search URL", async () => {
  const harness = createHarness();
  const response = await harness.send(
    {
      type: "JAVBOSS_SCRAPE_OPEN_RELAY",
      sessionId: SESSION_ID,
      url: "https://avsox.shop/tw/search/030919_047",
    },
    {
      id: 1,
      windowId: 5,
      url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/bridge.html",
    },
  );

  assert.deepEqual(plain(response), { ok: true });
  assert.deepEqual(plain(harness.data.get(`${RELAY_PREFIX}10`)), {
    sessionId: SESSION_ID,
    origin: "https://avsox.shop",
  });
});

test("a tab with the temporary marker can claim the scrape session", async () => {
  const harness = createHarness();
  const response = await harness.send(
    { type: "JAVBOSS_SCRAPE_IS_RELAY", sessionId: SESSION_ID },
    { id: 2, url: "https://www.javbus.com/search/ABC-123" },
  );

  assert.deepEqual(plain(response), {
    ok: true,
    relay: true,
    sessionId: SESSION_ID,
  });
  assert.deepEqual(plain(harness.data.get(`${RELAY_PREFIX}2`)), {
    sessionId: SESSION_ID,
    origin: "https://www.javbus.com",
  });
});

test("missing or invalid current tokens never send a download request", async () => {
  for (const apiToken of ["", "invalid"]) {
    const harness = createHarness({
      magnetSettings: { enabled: true, serverUrl: "https://boss.example" },
      connectionSettings: { serverUrl: "https://boss.example", apiToken },
    });
    const response = await harness.send(
      {
        type: "JAVBOSS_DOWNLOAD_MAGNET",
        magnetUrl:
          "magnet:?xt=urn:btih:0123456789ABCDEF0123456789ABCDEF01234567",
      },
      { id: 2, url: "https://example.com" },
    );
    assert.equal(response.ok, false);
    assert.equal(harness.fetchCalls.length, 0);
    assert.match(response.error, /Token/);
  }
});

test("content settings and updates never expose the server token", async () => {
  const harness = createHarness({
    magnetSettings: { enabled: true, serverUrl: "https://boss.example" },
    connectionSettings: {
      serverUrl: "https://boss.example",
      apiToken: TEST_TOKEN,
    },
  });
  const response = await harness.send(
    { type: "JAVBOSS_MAGNET_SETTINGS" },
    { id: 2, url: "https://example.com" },
  );
  assert.deepEqual(plain(response), { enabled: true });
  harness.listeners.storage(
    { "javboss:magnet-download-settings": {} },
    "local",
  );
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(plain(harness.sentMessages), [
    {
      tabId: 2,
      message: { type: "JAVBOSS_MAGNET_SETTINGS_CHANGED", enabled: true },
    },
  ]);
});

test("an expired token produces a reauthorization message", async () => {
  const harness = createHarness({
    magnetSettings: { enabled: true, serverUrl: "https://boss.example" },
    connectionSettings: {
      serverUrl: "https://boss.example",
      apiToken: TEST_TOKEN,
    },
    responseStatus: 401,
  });
  const response = await harness.send(
    {
      type: "JAVBOSS_DOWNLOAD_MAGNET",
      magnetUrl: "magnet:?xt=urn:btih:0123456789ABCDEF0123456789ABCDEF01234567",
    },
    { id: 2, url: "https://example.com" },
  );
  assert.equal(response.ok, false);
  assert.match(response.error, /重新生成/);
  assert.equal(response.error.includes(TEST_TOKEN), false);
});

test("unsupported protocols and unavailable private storage fail closed", async () => {
  for (const options of [
    { serverUrl: "ftp://boss.example" },
    { serverUrl: "https://boss.example", privateStorageFailure: true },
  ]) {
    const harness = createHarness({
      ...options,
      magnetSettings: { enabled: true, serverUrl: options.serverUrl },
      connectionSettings: {
        serverUrl: options.serverUrl,
        apiToken: TEST_TOKEN,
      },
    });
    const response = await harness.send(
      {
        type: "JAVBOSS_DOWNLOAD_MAGNET",
        magnetUrl:
          "magnet:?xt=urn:btih:0123456789ABCDEF0123456789ABCDEF01234567",
      },
      { id: 2, url: "https://example.com" },
    );
    assert.equal(response.ok, false);
    assert.equal(harness.fetchCalls.length, 0);
  }
});

test("servers can use HTTP and messages cannot override the destination", async () => {
  for (const serverUrl of [
    "http://127.0.0.1:17654",
    "http://localhost:17654",
    "http://[::1]:17654",
    "http://192.168.1.20:17654/javboss",
    "http://boss.example",
  ]) {
    const harness = createHarness({
      magnetSettings: { enabled: true, serverUrl },
      connectionSettings: { serverUrl, apiToken: TEST_TOKEN },
    });
    const response = await harness.send(
      {
        type: "JAVBOSS_DOWNLOAD_MAGNET",
        magnetUrl:
          "magnet:?xt=urn:btih:0123456789ABCDEF0123456789ABCDEF01234567",
        serverUrl: "https://untrusted.example",
        token: "untrusted",
      },
      { id: 2, url: "https://example.com" },
    );
    assert.equal(response.ok, true);
    assert.equal(harness.fetchCalls[0].url, `${serverUrl}/extension/downloads`);
    assert.equal(
      harness.fetchCalls[0].options.headers.Authorization,
      `Bearer ${TEST_TOKEN}`,
    );
  }
});

test("downloads use the latest connection pair and never expose it in change notifications", async () => {
  const harness = createHarness({
    magnetSettings: { enabled: true, serverUrl: "https://obsolete.example" },
    connectionSettings: {
      serverUrl: "https://first.example",
      apiToken: TEST_TOKEN,
    },
  });
  const nextToken = "jbe_" + "b".repeat(43);
  harness.settingsData.set("javboss:connection-settings", {
    serverUrl: "https://current.example",
    apiToken: nextToken,
  });
  harness.listeners.storage({ "javboss:connection-changed": {} }, "local");
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(plain(harness.sentMessages), [
    {
      tabId: 2,
      message: { type: "JAVBOSS_JAV_OWNERSHIP_REFRESH" },
    },
    {
      tabId: 2,
      message: { type: "JAVBOSS_MAGNET_SETTINGS_CHANGED", enabled: true },
    },
  ]);
  const response = await harness.send(
    {
      type: "JAVBOSS_DOWNLOAD_MAGNET",
      magnetUrl: "magnet:?xt=urn:btih:0123456789ABCDEF0123456789ABCDEF01234567",
    },
    { id: 2, url: "https://example.com" },
  );
  assert.equal(response.ok, true);
  assert.equal(
    harness.fetchCalls[0].url,
    "https://current.example/extension/downloads",
  );
  assert.equal(
    harness.fetchCalls[0].options.headers.Authorization,
    `Bearer ${nextToken}`,
  );
});

test("ownership batches use connection credentials without enabling downloads", async () => {
  const harness = createHarness({
    connectionSettings: {
      serverUrl: "http://192.168.1.20:17654/javboss",
      apiToken: TEST_TOKEN,
    },
    responsePayload: {
      items: [
        { code: "ABC-123", owned: true, private_path: "/secret" },
        { code: "ABC-124", owned: false },
      ],
    },
  });
  const response = await harness.send(
    { type: "JAVBOSS_JAV_OWNERSHIP", codes: ["ABC-123", "ABC-124", "ABC-123"] },
    { id: 2, url: "https://javdb.com/" },
  );
  assert.deepEqual(plain(response), {
    ok: true,
    items: [
      { code: "ABC-123", owned: true },
      { code: "ABC-124", owned: false },
    ],
  });
  const { url, options } = harness.fetchCalls[0];
  assert.equal(
    url,
    "http://192.168.1.20:17654/javboss/extension/jav/ownership",
  );
  assert.equal(options.headers.Authorization, `Bearer ${TEST_TOKEN}`);
  assert.equal(options.credentials, "omit");
  assert.equal(options.redirect, "error");
  assert.equal(options.method, "POST");
  assert.deepEqual(JSON.parse(options.body), { codes: ["ABC-123", "ABC-124"] });
  assert.ok(options.signal instanceof AbortSignal);
});

test("ownership rejects other sites and malformed batches before fetching", async () => {
  const harness = createHarness({
    connectionSettings: {
      serverUrl: "https://boss.example",
      apiToken: TEST_TOKEN,
    },
  });
  for (const url of [
    "https://javdb.com.evil.example/",
    "https://www.javbus.com.evil.example/",
    "https://www.javlibrary.com.evil.example/",
    "http://javdb.com/",
    "",
  ]) {
    const response = await harness.send(
      { type: "JAVBOSS_JAV_OWNERSHIP", codes: ["ABC-123"] },
      { id: 2, url },
    );
    assert.equal(response.ok, false);
  }
  for (const codes of [
    null,
    [],
    [123],
    [""],
    ["ABC%"],
    ["A".repeat(129)],
    Array(201).fill("ABC-123"),
  ]) {
    const response = await harness.send(
      { type: "JAVBOSS_JAV_OWNERSHIP", codes },
      { id: 2, url: "https://javdb.com/" },
    );
    assert.equal(response.ok, false);
  }
  assert.equal(harness.fetchCalls.length, 0);
});

test("ownership accepts JavBus, JavLibrary and AVSOX and refreshes all supported sites", async () => {
  const harness = createHarness({
    connectionSettings: {
      serverUrl: "https://boss.example",
      apiToken: TEST_TOKEN,
    },
    responsePayload: { items: [{ code: "IPX-228", owned: true }] },
  });
  for (const url of [
    "https://www.javbus.com/IPX-228",
    "https://www.javlibrary.com/cn/?v=test",
    "https://avsox.shop/",
  ]) {
    const response = await harness.send(
      { type: "JAVBOSS_JAV_OWNERSHIP", codes: ["IPX-228"] },
      { id: 2, url },
    );
    assert.deepEqual(plain(response), {
      ok: true,
      items: [{ code: "IPX-228", owned: true }],
    });
  }
  harness.listeners.storage({ "javboss:connection-changed": {} }, "local");
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(plain(harness.tabQueries.find((query) => query.url)?.url), [
    "https://javdb.com/*",
    "https://www.javbus.com/*",
    "https://www.javlibrary.com/*",
    "https://avsox.shop/*",
  ]);
});

test("ownership never turns missing configuration, server errors or incomplete responses into unowned results", async () => {
  for (const options of [
    { connectionSettings: {} },
    { responseStatus: 401 },
    { responseStatus: 404 },
    { fetchFailure: true },
    { responsePayload: {} },
    { responsePayload: { items: [{ code: "ABC-123", owned: "false" }] } },
    { responsePayload: { items: [{ code: "ABC-124", owned: true }] } },
    { privateStorageFailure: true },
  ]) {
    const harness = createHarness({
      connectionSettings: {
        serverUrl: "https://boss.example",
        apiToken: TEST_TOKEN,
      },
      ...options,
    });
    const response = await harness.send(
      { type: "JAVBOSS_JAV_OWNERSHIP", codes: ["ABC-123"] },
      { id: 2, url: "https://javdb.com/v/test" },
    );
    assert.equal(response.ok, false);
    assert.equal(typeof response.error, "string");
    assert.equal(response.items, undefined);
    assert.equal(JSON.stringify(response).includes(TEST_TOKEN), false);
  }
});

test("disabled ownership skips server requests and broadcasts only the preference", async () => {
  const harness = createHarness({
    connectionSettings: {
      serverUrl: "https://boss.example",
      apiToken: TEST_TOKEN,
    },
    ownershipSettings: { enabled: false },
    responsePayload: { items: [{ code: "ABC-123", owned: true }] },
  });
  const message = { type: "JAVBOSS_JAV_OWNERSHIP", codes: ["ABC-123"] };
  const sender = { id: 2, url: "https://javdb.com/" };
  assert.deepEqual(plain(await harness.send(message, sender)), {
    ok: true,
    enabled: false,
    items: [],
  });
  assert.equal(harness.fetchCalls.length, 0);
  harness.listeners.storage(
    { "javboss:ownership-settings": { newValue: { enabled: false } } },
    "local",
  );
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(plain(harness.sentMessages), [
    {
      tabId: 2,
      message: { type: "JAVBOSS_OWNERSHIP_SETTINGS_CHANGED", enabled: false },
    },
  ]);
  assert.deepEqual(plain(harness.tabQueries[0].url), [
    "https://javdb.com/*",
    "https://www.javbus.com/*",
    "https://www.javlibrary.com/*",
    "https://avsox.shop/*",
  ]);
  harness.settingsData.set("javboss:ownership-settings", { enabled: true });
  assert.equal((await harness.send(message, sender)).items[0].owned, true);
  assert.equal(harness.fetchCalls.length, 1);
  harness.listeners.storage(
    { "javboss:ownership-settings": { newValue: { enabled: true } } },
    "local",
  );
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(plain(harness.sentMessages.at(-1)), {
    tabId: 2,
    message: { type: "JAVBOSS_OWNERSHIP_SETTINGS_CHANGED", enabled: true },
  });
});

const BRIDGE_TAB = {
  id: 1,
  url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/bridge.html",
};
const SETTINGS_TAB = {
  id: 1,
  url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/popup.html",
};

test("Chrome granting the requested host completes a staged save without a popup callback", async () => {
  const origin = "https://mirror.example";
  const host = `${origin}/*`;
  const harness = createHarness();
  const mirrors = { javbus: origin };
  const save = {
    type: "JAVBOSS_SAVE_MIRRORS",
    requestId: "mirror-request-1234",
    mirrors,
  };
  const pendingKey = "javboss:pending-mirror-save";
  const settingsKey = "javboss:metadata-mirrors";
  assert.deepEqual(plain(await harness.send(save, SETTINGS_TAB)), {
    ok: true,
    pending: true,
  });
  assert.equal(harness.settingsData.has(settingsKey), false);
  assert.equal(harness.registered.size, 0);

  harness.listeners.permissionsAdded({ origins: ["https://other.example/*"] });
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(harness.data.has(pendingKey), true);
  assert.equal(harness.settingsData.has(settingsKey), false);

  harness.mirrorPermissions.add(host);
  harness.listeners.permissionsAdded({ origins: [host] });
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(harness.data.has(pendingKey), false);
  assert.deepEqual(plain(harness.settingsData.get(settingsKey)), mirrors);
  assert.deepEqual(
    plain(harness.registered.get("javboss-metadata-mirror-javbus").matches),
    [host],
  );
});

test("denying a pending mirror save leaves the saved configuration intact", async () => {
  const harness = createHarness();
  const requestId = "mirror-request-1234";
  const host = "https://mirror.example/*";
  await harness.send(
    {
      type: "JAVBOSS_SAVE_MIRRORS",
      requestId,
      mirrors: { javbus: "https://mirror.example" },
    },
    SETTINGS_TAB,
  );
  await harness.send(
    {
      type: "JAVBOSS_FINISH_MIRROR_SAVE",
      requestId,
      granted: false,
    },
    SETTINGS_TAB,
  );
  harness.mirrorPermissions.add(host);
  harness.listeners.permissionsAdded({ origins: [host] });
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(harness.settingsData.has("javboss:metadata-mirrors"), false);
  assert.equal(harness.registered.size, 0);
});

test("configured mirrors receive authorized scripts and the same scrape routes as the original sites", async () => {
  const sites = {
    javdb: "https://javdb.com/search?q=ABC-123&f=all",
    javbus: "https://www.javbus.com/ABC-123",
    javlibrary:
      "https://www.javlibrary.com/tw/vl_searchbyid.php?keyword=ABC-123",
    avsox: "https://avsox.shop/tw/search/ABC-123",
  };
  const mirrors = Object.fromEntries(
    Object.keys(sites).map((id) => [id, `https://${id}.mirror.example`]),
  );
  const harness = createHarness({
    mirrorPermissions: Object.values(mirrors).map((origin) => `${origin}/*`),
    connectionSettings: {
      serverUrl: "https://boss.example",
      apiToken: TEST_TOKEN,
    },
    responsePayload: { items: [{ code: "ABC-123", owned: true }] },
  });
  const save = { type: "JAVBOSS_SAVE_MIRRORS", mirrors };
  assert.equal((await harness.send(save, BRIDGE_TAB)).ok, false);
  assert.equal(harness.registered.size, 0);
  assert.equal((await harness.send(save, SETTINGS_TAB)).ok, true);
  assert.equal(harness.registered.size, 4);

  for (const [id, url] of Object.entries(sites)) {
    const script = harness.registered.get(`javboss-metadata-mirror-${id}`);
    assert.deepEqual(plain(script.matches), [`${mirrors[id]}/*`]);
    assert.deepEqual(plain(script.js), [
      `content/${id}-parser.js`,
      ...(id === "javdb" ? ["content/javdb-assist.js"] : []),
      "content/scrape-content.js",
      "content/jav-ownership.js",
    ]);
    assert.equal(
      script.runAt,
      id === "javdb" ? "document_start" : "document_idle",
    );
    assert.equal(
      (
        await harness.send(
          {
            type: "JAVBOSS_SCRAPE_OPEN_RELAY",
            sessionId: SESSION_ID,
            url,
          },
          BRIDGE_TAB,
        )
      ).ok,
      true,
    );
    const canonical = new URL(url);
    const destination = `${mirrors[id]}${canonical.pathname}${canonical.search}`;
    assert.equal(harness.updatedTabs.at(-1).properties.url, destination);

    const source = { id: 10, url: destination };
    const relay = { type: "JAVBOSS_SCRAPE_IS_RELAY" };
    assert.equal((await harness.send(relay, source)).relay, true);
    assert.equal((await harness.send(relay, { ...source, url })).relay, false);
    const submit = {
      type: "JAVBOSS_SCRAPE_SUBMIT_RELAY",
      payload: { code: "ABC-123" },
    };
    assert.equal((await harness.send(submit, source)).ok, true);
    assert.equal((await harness.send(submit, { ...source, url })).ok, false);
    const lookup = { type: "JAVBOSS_JAV_OWNERSHIP", codes: ["ABC-123"] };
    assert.equal(
      (await harness.send(lookup, { id: 21, url: destination })).items[0].owned,
      true,
    );
  }
  assert.ok(
    harness.fetchCalls.every(
      ({ url }) => url === "https://boss.example/extension/jav/ownership",
    ),
  );
});

test("JavDB card assistance and the search-only fallback both use the same mirror", async () => {
  const origin = "https://db.mirror.example";
  const harness = createHarness({
    mirrors: { javdb: origin },
    mirrorPermissions: [`${origin}/*`],
  });
  const message = {
    type: "JAVBOSS_JAVDB_OPEN_ASSIST",
    sessionId: SESSION_ID,
    url: "https://javdb.com/search?q=ABC-123&f=all",
    fallbackUrl: "https://javdb.com/search?f=actor&q=Sample",
    request: { target: "idol", code: "ABC-123", name: "Sample" },
  };
  assert.equal((await harness.send(message, BRIDGE_TAB)).ok, true);
  assert.equal(
    harness.updatedTabs.at(-1).properties.url,
    `${origin}/search?q=ABC-123&f=all`,
  );
  const getAssist = { type: "JAVBOSS_JAVDB_GET_ASSIST" };
  assert.equal(
    (await harness.send(getAssist, { id: 10, url: `${origin}/v/movie` }))
      .request.code,
    "ABC-123",
  );
  assert.equal(
    (await harness.send(getAssist, { id: 10, url: message.url })).request,
    null,
  );

  harness.settingsData.set("javboss:javdb-settings", { autoRedirect: false });
  assert.equal((await harness.send(message, BRIDGE_TAB)).ok, true);
  assert.equal(
    harness.createdTabs.at(-1).url,
    `${origin}/search?f=actor&q=Sample`,
  );
  harness.settingsData.set("javboss:javdb-settings", { autoRedirect: true });
  assert.equal(
    (await harness.send({ ...message, url: "", request: {} }, BRIDGE_TAB)).ok,
    true,
  );
  assert.equal(
    harness.createdTabs.at(-1).url,
    `${origin}/search?f=actor&q=Sample`,
  );
});

test("mirror changes retire old scripts and revocation restores official navigation", async () => {
  const previous = "https://old.mirror.example";
  const next = "https://new.mirror.example";
  const harness = createHarness({
    mirrors: { javbus: previous },
    mirrorPermissions: [`${previous}/*`, `${next}/*`],
  });
  harness.listeners.startup();
  await new Promise((resolve) => setImmediate(resolve));
  assert.deepEqual(
    plain(harness.registered.get("javboss-metadata-mirror-javbus").matches),
    [`${previous}/*`],
  );

  for (const javbus of [
    "http://invalid.example",
    "https://*.invalid.example",
    "https://www.javlibrary.com",
    "https://x.example/root",
    "https://ungranted.example",
  ]) {
    const response = await harness.send(
      { type: "JAVBOSS_SAVE_MIRRORS", mirrors: { javbus } },
      SETTINGS_TAB,
    );
    assert.equal(response.ok, false, javbus);
  }
  const save = { type: "JAVBOSS_SAVE_MIRRORS", mirrors: { javbus: next } };
  assert.equal((await harness.send(save, SETTINGS_TAB)).ok, true);
  assert.deepEqual(
    plain(harness.registered.get("javboss-metadata-mirror-javbus").matches),
    [`${next}/*`],
  );
  assert.deepEqual(plain(harness.sentMessages.at(-1).message), {
    type: "JAVBOSS_MIRRORS_DISABLED",
    origins: [previous],
  });

  harness.mirrorPermissions.delete(`${next}/*`);
  harness.listeners.permissionsRemoved();
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(harness.registered.size, 0);
  assert.deepEqual(plain(harness.sentMessages.at(-1).message), {
    type: "JAVBOSS_MIRRORS_DISABLED",
    origins: [next],
  });
  const url = "https://www.javbus.com/ABC-123";
  assert.equal(
    (
      await harness.send(
        { type: "JAVBOSS_SCRAPE_OPEN_RELAY", sessionId: SESSION_ID, url },
        BRIDGE_TAB,
      )
    ).ok,
    true,
  );
  assert.equal(harness.updatedTabs.at(-1).properties.url, url);
  assert.equal(
    (
      await harness.send(
        { type: "JAVBOSS_JAV_OWNERSHIP", codes: ["ABC-123"] },
        { id: 10, url: next },
      )
    ).ok,
    false,
  );

  assert.equal(
    (await harness.send({ ...save, mirrors: {} }, SETTINGS_TAB)).ok,
    true,
  );
  assert.deepEqual(
    plain(harness.settingsData.get("javboss:metadata-mirrors")),
    {},
  );
});

const PERMISSION_TAB = {
  id: 10,
  url: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn/assist-permission.html",
};

function appAssistMessage(origin) {
  return {
    type: "JAVBOSS_JAVDB_OPEN_ASSIST",
    sessionId: SESSION_ID,
    useAppURL: true,
    url: `${origin}/search?q=ABC-123&f=all`,
    fallbackUrl: `${origin}/search?q=ABC-123&f=all`,
    request: { target: "movie", code: "ABC-123" },
  };
}

test("app destinations override extension mirrors for assisted and ordinary navigation", async () => {
  for (const origin of [
    "https://javdb.com",
    "https://app.example:8443",
    "http://127.0.0.1:8765",
  ]) {
    const parsed = new URL(origin);
    const pattern = `${parsed.protocol}//${parsed.hostname}/*`;
    const mirrors = { javdb: "https://extension.example" };
    const harness = createHarness({
      mirrors,
      mirrorPermissions: [pattern, "https://extension.example/*"],
    });
    const message = appAssistMessage(origin);
    assert.equal((await harness.send(message, BRIDGE_TAB)).ok, true);
    assert.equal(harness.updatedTabs.at(-1).properties.url, message.url);
    assert.equal(harness.data.get(`${JAVDB_ASSIST_PREFIX}10`).origin, origin);
    assert.deepEqual(
      harness.settingsData.get("javboss:metadata-mirrors"),
      mirrors,
    );
    const get = { type: "JAVBOSS_JAVDB_GET_ASSIST" };
    assert.equal(
      (await harness.send(get, { id: 10, url: message.url })).request.code,
      "ABC-123",
    );
    assert.equal(
      (await harness.send(get, { id: 11, url: message.url })).request,
      null,
    );
    assert.equal(
      (
        await harness.send(get, {
          id: 10,
          url: "https://extension.example/v/one",
        })
      ).request,
      null,
    );
    if (origin !== "https://javdb.com") {
      const script = [...harness.registered.values()].find((script) =>
        script.id.startsWith("javboss-javdb-assist-"),
      );
      assert.deepEqual(plain(script.matches), [pattern]);
      assert.deepEqual(plain(script.js), [
        "content/javdb-parser.js",
        "content/javdb-assist.js",
      ]);
      assert.equal(script.persistAcrossSessions, false);
      harness.mirrorPermissions.delete(pattern);
      assert.equal(
        (await harness.send(get, { id: 10, url: message.url })).request,
        null,
      );
    }
    harness.settingsData.set("javboss:javdb-settings", { autoRedirect: false });
    assert.equal((await harness.send(message, BRIDGE_TAB)).ok, true);
    assert.equal(harness.createdTabs.at(-1).url, message.fallbackUrl);
  }
});

test("a new app destination requests permission and continues only its own pending tab", async () => {
  for (const granted of [true, false]) {
    const harness = createHarness();
    const message = appAssistMessage("https://app.example:8443");
    assert.equal((await harness.send(message, BRIDGE_TAB)).ok, true);
    assert.equal(harness.updatedTabs.at(-1).properties.url, PERMISSION_TAB.url);
    assert.equal(harness.data.has(`${JAVDB_ASSIST_PREFIX}10`), false);
    const get = { type: "JAVBOSS_JAVDB_GET_PERMISSION_REQUEST" };
    assert.deepEqual(plain(await harness.send(get, PERMISSION_TAB)), {
      ok: true,
      origin: "https://app.example:8443",
      pattern: "https://app.example/*",
    });
    assert.equal(
      (await harness.send(get, { ...PERMISSION_TAB, id: 11 })).ok,
      false,
    );
    assert.equal(
      (await harness.send(get, { id: 10, url: message.url })).ok,
      false,
    );
    if (granted) harness.mirrorPermissions.add("https://app.example/*");
    assert.equal(
      (
        await harness.send(
          { type: "JAVBOSS_JAVDB_CONTINUE_PERMISSION_REQUEST", granted },
          PERMISSION_TAB,
        )
      ).ok,
      true,
    );
    assert.equal(harness.updatedTabs.at(-1).properties.url, message.url);
    assert.equal(harness.data.has(`${JAVDB_ASSIST_PREFIX}10`), granted);
    assert.equal((await harness.send(get, PERMISSION_TAB)).ok, false);
  }
});

test("invalid or mismatched app destinations cannot create tabs", async () => {
  for (const fallbackUrl of [
    "javascript:alert(1)",
    "file:///tmp/movie",
    "https://user:pass@app.example/",
    "https://different.example/search",
  ]) {
    const harness = createHarness();
    const message = { ...appAssistMessage("https://app.example"), fallbackUrl };
    // Both URLs must be valid when the app explicitly supplies a fallback.
    const result = await harness.send(message, BRIDGE_TAB);
    assert.equal(result.ok, false, fallbackUrl);
    assert.equal(harness.createdTabs.length, 0);
  }
});

test("failed assist script registration falls back to the configured search without stale state", async () => {
  const harness = createHarness({
    mirrorPermissions: ["https://app.example/*"],
    registrationFailure: true,
  });
  const message = appAssistMessage("https://app.example");
  assert.equal((await harness.send(message, BRIDGE_TAB)).ok, true);
  assert.equal(harness.updatedTabs.at(-1).properties.url, message.fallbackUrl);
  assert.equal(harness.data.has(`${JAVDB_ASSIST_PREFIX}10`), false);
});
