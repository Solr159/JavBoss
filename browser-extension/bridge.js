(() => {
  const BRIDGE_VERSION = 1;
  const SESSION_PATTERN = /^[a-zA-Z0-9_-]{8,128}$/;
  let parentOrigin = "";
  let sessionId = "";

  function validSessionID(value) {
    const candidate = String(value || "");
    return SESSION_PATTERN.test(candidate) ? candidate : "";
  }

  function isHttpOrigin(value) {
    try {
      const parsed = new URL(String(value || ""));
      return parsed.protocol === "http:" || parsed.protocol === "https:";
    } catch {
      return false;
    }
  }

  function postToParent(message) {
    if (!parentOrigin || window.parent === window) return;
    window.parent.postMessage(
      { ...message, version: BRIDGE_VERSION, sessionId },
      parentOrigin,
    );
  }

  async function forwardToRuntime(runtimeMessage, statusType, request) {
    let dispatched = false;
    try {
      // A stale extension context can throw before returning a Promise.
      const responsePromise = chrome.runtime.sendMessage(runtimeMessage);
      dispatched = true;
      const response = await responsePromise;
      postToParent({
        type: statusType,
        ok: Boolean(response?.ok),
        error: String(response?.error || ""),
      });
    } catch (error) {
      const detail = String(error?.message || error || "extension error");
      const contextInvalidated = /Extension context invalidated/i.test(detail);
      postToParent({
        type: statusType,
        ok: false,
        error: detail,
        ...(contextInvalidated ? { contextInvalidated: true } : {}),
        // Only a synchronous failure guarantees the worker never received it.
        ...(!dispatched && contextInvalidated ? { retryRequest: request } : {}),
      });
    }
  }

  window.addEventListener("message", (event) => {
    if (event.source !== window.parent) return;
    const message = event.data;
    if (message?.type === "JAVBOSS_EXTENSION_CONNECT") {
      const requestedSessionId = validSessionID(message.sessionId);
      if (!requestedSessionId || !isHttpOrigin(event.origin)) return;
      parentOrigin = event.origin;
      sessionId = requestedSessionId;
      postToParent({
        type: "JAVBOSS_EXTENSION_READY",
        supportsMirrors: true,
        supportsAppURL: true,
      });
      return;
    }
    const openMessageTypes = new Set([
      "JAVBOSS_SCRAPE_OPEN",
      "JAVBOSS_JAVDB_OPEN",
    ]);
    if (
      !parentOrigin ||
      event.origin !== parentOrigin ||
      !openMessageTypes.has(message?.type) ||
      validSessionID(message.sessionId) !== sessionId
    ) {
      return;
    }

    const runtimeMessage =
      message.type === "JAVBOSS_JAVDB_OPEN"
        ? {
            type: "JAVBOSS_JAVDB_OPEN_ASSIST",
            sessionId,
            url: String(message.url || ""),
            fallbackUrl: String(message.fallbackUrl || ""),
            request: message.request,
            ...(message.useAppURL === true ? { useAppURL: true } : {}),
          }
        : {
            type: "JAVBOSS_SCRAPE_OPEN_RELAY",
            sessionId,
            url: String(message.url || ""),
          };
    const statusType =
      message.type === "JAVBOSS_JAVDB_OPEN"
        ? "JAVBOSS_JAVDB_OPEN_STATUS"
        : "JAVBOSS_SCRAPE_OPEN_STATUS";
    void forwardToRuntime(runtimeMessage, statusType, message);
  });

  chrome.runtime.onMessage.addListener((message, _sender, sendResponse) => {
    if (
      message?.type !== "JAVBOSS_SCRAPE_BRIDGE_METADATA" ||
      validSessionID(message.sessionId) !== sessionId
    ) {
      return;
    }
    postToParent({
      type: "JAVBOSS_SCRAPE_METADATA",
      payload: message.payload,
    });
    sendResponse({ ok: true });
    return false;
  });
})();
