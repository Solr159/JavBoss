(() => {
  const allow = document.getElementById("allow");
  const skip = document.getElementById("skip");
  const status = document.getElementById("status");
  let pattern = "";

  function setBusy(busy) {
    allow.disabled = busy;
    skip.disabled = busy;
  }

  async function continueNavigation(granted) {
    const response = await chrome.runtime.sendMessage({
      type: "JAVBOSS_JAVDB_CONTINUE_PERMISSION_REQUEST",
      granted,
    });
    if (!response?.ok)
      throw new Error(response?.error || "无法打开 JavDB，请重试。");
  }

  allow.addEventListener("click", async () => {
    setBusy(true);
    status.textContent = "";
    try {
      // Request directly in the click handler to retain the browser's user gesture.
      const granted = await chrome.permissions.request({ origins: [pattern] });
      await continueNavigation(granted);
    } catch (error) {
      status.textContent = error.message;
      setBusy(false);
    }
  });

  skip.addEventListener("click", async () => {
    setBusy(true);
    try {
      await continueNavigation(false);
    } catch (error) {
      status.textContent = error.message;
      setBusy(false);
    }
  });

  async function initialize() {
    try {
      const response = await chrome.runtime.sendMessage({
        type: "JAVBOSS_JAVDB_GET_PERMISSION_REQUEST",
      });
      if (!response?.ok)
        throw new Error(response?.error || "无法读取 JavDB 地址，请重试。");
      pattern = response.pattern;
      document.getElementById("destination").textContent = response.origin;
      setBusy(false);
    } catch (error) {
      status.textContent = error.message;
    }
  }
  void initialize();
})();
