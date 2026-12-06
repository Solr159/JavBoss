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
