(() => {
  const parser = globalThis.JavBossJavDBParser;
  if (!parser || window.top !== window || globalThis.JavBossJavDBAssistStarted)
    return;
  globalThis.JavBossJavDBAssistStarted = true;
  let disabled = false;
  const JAVDB_ASSIST_SESSION_STORAGE_KEY = "javboss:javdb-assist-request";
  let javDBAssistMask = null;

  function storedJavDBAssistRequest() {
    try {
      return parser.assistedNavigationRequest?.(
        JSON.parse(
          window.sessionStorage.getItem(JAVDB_ASSIST_SESSION_STORAGE_KEY) ||
            "null",
        ),
      );
    } catch {
      return null;
    }
  }

  function storeJavDBAssistRequest(request) {
    try {
      if (request) {
        window.sessionStorage.setItem(
          JAVDB_ASSIST_SESSION_STORAGE_KEY,
          JSON.stringify(request),
        );
      } else {
        window.sessionStorage.removeItem(JAVDB_ASSIST_SESSION_STORAGE_KEY);
      }
    } catch {
      // The extension session state remains the source of truth.
    }
  }

  function maskJavDBNavigation() {
    const root = document.documentElement;
    const style = document.createElement("style");
    root.setAttribute("data-javboss-assisted-navigation", "");
    style.textContent = `
      html[data-javboss-assisted-navigation] {
        background: #fff !important;
        color-scheme: only light !important;
      }
      html[data-javboss-assisted-navigation]::before {
        content: "" !important;
        position: fixed !important;
        inset: 0 !important;
        z-index: 2147483647 !important;
        background: #fff !important;
      }
    `;
    root.appendChild(style);
    return style;
  }

  function revealJavDBPage() {
    javDBAssistMask?.remove();
    javDBAssistMask = null;
    document.documentElement.removeAttribute(
      "data-javboss-assisted-navigation",
    );
  }

  async function javDBAssistRequest() {
    const response = await chrome.runtime
      .sendMessage({ type: "JAVBOSS_JAVDB_GET_ASSIST" })
      .catch(() => null);
    return parser.assistedNavigationRequest?.(response?.request);
  }

  function startJavDBAssist(request) {
    if (disabled || !request) {
      storeJavDBAssistRequest(null);
      revealJavDBPage();
      return;
    }
    storeJavDBAssistRequest(request);
    if (
      parser.isAssistedNavigationTargetURL?.(location.href, request) === true
    ) {
      storeJavDBAssistRequest(null);
      revealJavDBPage();
      chrome.runtime
        .sendMessage({ type: "JAVBOSS_JAVDB_COMPLETE_ASSIST" })
        .catch(() => {});
      return;
    }
    let completionStarted = false;
    let completionTimer = 0;

    const completeNavigation = () => {
      if (completionStarted) return;
      completionStarted = true;
      window.clearTimeout(completionTimer);
      storeJavDBAssistRequest(null);
      chrome.runtime
        .sendMessage({ type: "JAVBOSS_JAVDB_COMPLETE_ASSIST" })
        .catch(() => {})
        .finally(revealJavDBPage);
    };
    completionTimer = window.setTimeout(completeNavigation, 15000);

    const navigateOrComplete = () => {
      if (disabled || completionStarted) return false;
      const directURL = parser.findAssistedNavigationURL?.(
        document,
        location.href,
        request,
      );
      if (directURL && directURL !== location.href) {
        window.clearTimeout(completionTimer);
        location.replace(directURL);
        return true;
      }
      completeNavigation();
      return false;
    };

    // The result links only need the DOM. Waiting for images/frames can outlast
    // the assist deadline and discard a request whose exact match is already present.
    if (document.readyState !== "loading") navigateOrComplete();
    else
      document.addEventListener("DOMContentLoaded", navigateOrComplete, {
        once: true,
      });
  }

  chrome.runtime.onMessage.addListener((message) => {
    if (
      message?.type === "JAVBOSS_MIRRORS_DISABLED" &&
      message.origins.includes(location.origin)
    ) {
      void (async () => {
        if (await javDBAssistRequest()) return;
        disabled = true;
        storeJavDBAssistRequest(null);
        revealJavDBPage();
      })();
    }
  });

  if (window.top === window) {
    const synchronousRequest = storedJavDBAssistRequest();
    if (
      parser.isAssistedNavigationTargetURL?.(
        location.href,
        synchronousRequest,
      ) !== true
    ) {
      javDBAssistMask = maskJavDBNavigation();
    }
    void javDBAssistRequest().then(startJavDBAssist, revealJavDBPage);
  }
})();
