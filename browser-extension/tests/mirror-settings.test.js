const test = require("node:test");
const assert = require("node:assert/strict");
const { readFileSync } = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const origin = "https://www.seedmm.casa";
const requestId = "mirror-request-1234";
const readScript = (name) =>
  readFileSync(path.join(__dirname, "..", name), "utf8");

async function openSettings() {
  const fields = { disabled: true };
  const status = { textContent: "", classList: { toggle() {} } };
  const input = { value: "" };
  let submit;
  let finishPermissionRequest;
  const calls = [];
  const form = {
    querySelector: () => fields,
    elements: { namedItem: () => input },
    addEventListener: (_type, listener) => (submit = listener),
  };
  const controls = { "metadata-mirrors": form, "mirror-status": status };
  const context = vm.createContext({
    URL,
    crypto: { randomUUID: () => requestId },
    document: { getElementById: (id) => controls[id] },
    FormData: class {
      *[Symbol.iterator]() {
        yield ["javbus", input.value];
      }
    },
    chrome: {
      storage: { local: { get: async () => ({}) } },
      permissions: {
        request({ origins }) {
          calls.push({ origins: Array.from(origins) });
          return new Promise((resolve) => (finishPermissionRequest = resolve));
        },
      },
      runtime: {
        async sendMessage(message) {
          calls.push(JSON.parse(JSON.stringify(message)));
          return { ok: true, pending: message.type === "JAVBOSS_SAVE_MIRRORS" };
        },
      },
    },
  });
  vm.runInContext(readScript("metadata-sites.js"), context);
  vm.runInContext(readScript("mirror-settings.js"), context);
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(fields.disabled, false);
  input.value = origin;
  return {
    calls,
    status,
    save: () => submit({ preventDefault() {} }),
    finishPermission: (allowed) => finishPermissionRequest(allowed),
  };
}

test("the popup stages the mirror settings before requesting site access", async () => {
  const settings = await openSettings();
  const saving = settings.save();
  assert.deepEqual(settings.calls, [
    { type: "JAVBOSS_SAVE_MIRRORS", requestId, mirrors: { javbus: origin } },
    { origins: [`${origin}/*`] },
  ]);

  settings.finishPermission(true);
  await saving;
  assert.deepEqual(settings.calls.at(-1), {
    type: "JAVBOSS_FINISH_MIRROR_SAVE",
    requestId,
    granted: true,
  });
  assert.match(settings.status.textContent, /已保存/);
});

test("denying permission shows an explicit message and cancels the staged save", async () => {
  const settings = await openSettings();
  const saving = settings.save();
  settings.finishPermission(false);
  await saving;
  assert.deepEqual(settings.calls.at(-1), {
    type: "JAVBOSS_FINISH_MIRROR_SAVE",
    requestId,
    granted: false,
  });
  assert.match(settings.status.textContent, /未授权/);
});
