const test = require("node:test");
const assert = require("node:assert/strict");
const path = require("node:path");
const { pathToFileURL } = require("node:url");

const moduleURL = pathToFileURL(
  path.join(__dirname, "..", "..", "web", "src", "utils", "javdb.js"),
).href;

test("disabled assistant preserves the original JavDB URL", async () => {
  const { resolveJavDBOpenURL } = await import(moduleURL);
  const fallback =
    "https://javdb.com/search?f=actor&q=%E5%B2%AC%E3%81%AA%E3%81%AA%E3%81%BF";

  assert.equal(
    resolveJavDBOpenURL(
      fallback,
      { target: "idol", code: "IPX-228", name: "岬ななみ" },
      false,
    ),
    fallback,
  );
});

test("connected assistant opens a clean code search URL", async () => {
  const { resolveJavDBOpenURL } = await import(moduleURL);
  const fallback =
    "https://javdb.com/search?f=actor&q=%E5%B2%AC%E3%81%AA%E3%81%AA%E3%81%BF";
  const result = new URL(
    resolveJavDBOpenURL(
      fallback,
      { target: "idol", code: "IPX-228", name: "岬ななみ" },
      true,
    ),
  );

  assert.equal(result.pathname, "/search");
  assert.equal(result.searchParams.get("q"), "IPX-228");
  assert.equal(result.searchParams.get("f"), "all");
  assert.equal(result.hash, "");
});

test("cards with no sample code use the bridge for mirror-aware fallback searches", async () => {
  const listeners = {};
  const messages = [];
  const directOpens = [];
  const frame = {
    contentWindow: { postMessage: (message) => messages.push(message) },
    addEventListener: (type, listener) => (listeners[type] = listener),
    setAttribute() {},
    style: {},
  };
  const oldWindow = globalThis.window;
  const oldDocument = globalThis.document;
  globalThis.window = {
    addEventListener: (type, listener) => (listeners[type] = listener),
    setTimeout() {},
    open: (url) => directOpens.push(url),
  };
  globalThis.document = {
    createElement: () => frame,
    body: { appendChild() {} },
  };
  try {
    const { openJavDBWithAssist } = await import(moduleURL + "?mirror");
    listeners.load();
    const { sessionId } = messages[0];
    const ready = {
      source: frame.contentWindow,
      origin: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn",
      data: { type: "JAVBOSS_EXTENSION_READY", version: 1, sessionId },
    };
    const fallback = "https://javdb.com/search?f=actor&q=Sample";
    const request = { target: "idol", code: "", name: "Sample" };
    listeners.message(ready);
    openJavDBWithAssist(fallback, request);
    assert.deepEqual(directOpens, [fallback]);

    listeners.message({
      ...ready,
      data: { ...ready.data, supportsMirrors: true },
    });
    openJavDBWithAssist(fallback, request);
    assert.deepEqual(directOpens, [fallback]);
    assert.deepEqual(messages.at(-1), {
      type: "JAVBOSS_JAVDB_OPEN",
      sessionId,
      url: "",
      fallbackUrl: fallback,
      request,
    });
  } finally {
    globalThis.window = oldWindow;
    globalThis.document = oldDocument;
  }
});

test("configured destinations use a capable bridge and stay unchanged with old or absent extensions", async () => {
  const listeners = {};
  const messages = [];
  const directOpens = [];
  const frame = {
    contentWindow: { postMessage: (message) => messages.push(message) },
    addEventListener: (type, listener) => (listeners[type] = listener),
    setAttribute() {},
    style: {},
  };
  const oldWindow = globalThis.window;
  const oldDocument = globalThis.document;
  globalThis.window = {
    addEventListener: (type, listener) => (listeners[type] = listener),
    setTimeout() {},
    open: (url) => directOpens.push(url),
  };
  globalThis.document = {
    createElement: () => frame,
    body: { appendChild() {} },
  };
  try {
    const { openJavDBWithAssist } = await import(
      moduleURL + "?app-destination"
    );
    listeners.load();
    const { sessionId } = messages[0];
    const fallback = "http://mirror.example:8080/search?q=ABC-123&f=all";
    const request = { target: "movie", code: "ABC-123" };
    const open = () =>
      openJavDBWithAssist(fallback, request, { useAppURL: true });
    open();
    const ready = {
      source: frame.contentWindow,
      origin: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn",
      data: {
        type: "JAVBOSS_EXTENSION_READY",
        version: 1,
        sessionId,
        supportsMirrors: true,
      },
    };
    listeners.message(ready);
    open();
    assert.deepEqual(directOpens, [fallback, fallback]);
    listeners.message({
      ...ready,
      data: { ...ready.data, supportsAppURL: true },
    });
    open();
    assert.deepEqual(directOpens, [fallback, fallback]);
    assert.deepEqual(messages.at(-1), {
      type: "JAVBOSS_JAVDB_OPEN",
      sessionId,
      url: fallback,
      fallbackUrl: fallback,
      request,
      useAppURL: true,
    });
  } finally {
    globalThis.window = oldWindow;
    globalThis.document = oldDocument;
  }
});

test("an invalidated bridge is replaced and only an undispatched click is retried once", async () => {
  const frames = [];
  const listeners = {};
  const timers = [];
  const oldWindow = globalThis.window;
  const oldDocument = globalThis.document;
  globalThis.window = {
    addEventListener: (type, listener) => (listeners[type] = listener),
    setTimeout: (callback, delay) => timers.push({ callback, delay }),
    open: () =>
      assert.fail("a restored bridge should handle the original click"),
  };
  globalThis.document = {
    createElement() {
      const frame = {
        messages: [],
        events: {},
        style: {},
        setAttribute() {},
        remove() {
          this.removed = true;
        },
      };
      frame.contentWindow = {
        postMessage: (message) => frame.messages.push(message),
      };
      frame.addEventListener = (type, listener) =>
        (frame.events[type] = listener);
      frames.push(frame);
      return frame;
    },
    body: { appendChild() {} },
  };
  try {
    const { openJavDBWithAssist, isJavBossExtensionReady } = await import(
      moduleURL + "?recover"
    );
    frames[0].events.load();
    const { sessionId } = frames[0].messages[0];
    const receive = (frame, data) =>
      listeners.message({
        origin: "chrome-extension://iikdjhkpjihfkehccfmkpkdmenmbaacn",
        source: frame.contentWindow,
        data: { version: 1, sessionId, ...data },
      });
    const ready = {
      type: "JAVBOSS_EXTENSION_READY",
      supportsMirrors: true,
      supportsAppURL: true,
    };
    receive(frames[0], ready);
    const fallback = "http://app.example:8080/search?q=ABC-123&f=all";
    openJavDBWithAssist(
      fallback,
      { target: "movie", code: "ABC-123" },
      { useAppURL: true },
    );
    const request = frames[0].messages.at(-1);
    const failure = {
      type: "JAVBOSS_JAVDB_OPEN_STATUS",
      ok: false,
      contextInvalidated: true,
      retryRequest: request,
    };
    receive(frames[0], { ...failure, sessionId: "wrong-session" });
    assert.equal(frames.length, 1);
    receive(frames[0], failure);
    assert.equal(frames[0].removed, true);
    assert.equal(isJavBossExtensionReady(), false);
    receive(frames[0], ready);
    assert.equal(
      isJavBossExtensionReady(),
      false,
      "old iframe cannot restore readiness",
    );
    frames[1].events.load();
    receive(frames[1], ready);
    const retry = frames[1].messages.at(-1);
    assert.deepEqual(retry, { ...request, retried: true });
    receive(frames[1], ready);
    assert.equal(
      frames[1].messages.filter((message) => message.type === request.type)
        .length,
      1,
    );
    receive(frames[1], { ...failure, retryRequest: retry });
    frames[2].events.load();
    receive(frames[2], ready);
    assert.equal(
      frames[2].messages.filter((message) => message.type === request.type)
        .length,
      0,
    );

    openJavDBWithAssist(
      fallback,
      { target: "movie", code: "ABC-123" },
      { useAppURL: true },
    );
    receive(frames[2], { ...failure, retryRequest: frames[2].messages.at(-1) });
    timers
      .filter((timer) => timer.delay === 3000)
      .forEach((timer) => timer.callback());
    frames[3].events.load();
    receive(frames[3], ready);
    assert.equal(
      frames[3].messages.filter((message) => message.type === request.type)
        .length,
      0,
      "a late reconnect must not replay an expired click",
    );
    receive(frames[3], {
      type: "JAVBOSS_JAVDB_OPEN_STATUS",
      ok: false,
      contextInvalidated: true,
    });
    assert.equal(isJavBossExtensionReady(), false);
    frames[4].events.load();
    receive(frames[4], ready);
    assert.equal(
      frames[4].messages.filter((message) => message.type === request.type)
        .length,
      0,
      "a dispatched request with an unknown outcome must never be replayed",
    );
  } finally {
    globalThis.window = oldWindow;
    globalThis.document = oldDocument;
  }
});
