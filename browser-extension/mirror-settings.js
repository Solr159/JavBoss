(() => {
  const { sites, loadMirrors, validateMirrors } = JavBossMetadataSites;
  const form = document.getElementById("metadata-mirrors");
  const fields = form.querySelector("fieldset");
  const status = document.getElementById("mirror-status");

  function showMirrors(mirrors) {
    for (const id of Object.keys(sites)) {
      form.elements.namedItem(id).value = mirrors[id] || "";
    }
  }

  function showStatus(message, error = false) {
    status.textContent = message;
    status.classList.toggle("error", error);
  }

  async function initialize() {
    try {
      const mirrors = await loadMirrors();
      showMirrors(mirrors);
      fields.disabled = false;
      const origins = Object.values(mirrors).map((origin) => `${origin}/*`);
      if (origins.length && !(await chrome.permissions.contains({ origins }))) {
        showStatus("站点访问权限已撤销，请重新保存并授权。", true);
      }
    } catch (error) {
      showStatus(error.message, true);
    }
  }

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    try {
      const mirrors = validateMirrors(Object.fromEntries(new FormData(form)));
      fields.disabled = true;
      showStatus("");
      const requestId = crypto.randomUUID();
      const origins = Object.values(mirrors).map((origin) => `${origin}/*`);
      // Chrome may close the toolbar popup after the permission dialog.
      const save = chrome.runtime
        .sendMessage({
          type: "JAVBOSS_SAVE_MIRRORS",
          requestId,
          mirrors,
        })
        .catch((error) => ({ ok: false, error: error.message }));
      let granted = false;
      try {
        granted =
          !origins.length || (await chrome.permissions.request({ origins }));
      } finally {
        const response = await save;
        if (!response?.ok) {
          throw new Error(
            response?.error || "扩展后台未响应，请重新加载扩展后重试。",
          );
        }
        if (response.pending) {
          const finished = await chrome.runtime.sendMessage({
            type: "JAVBOSS_FINISH_MIRROR_SAVE",
            requestId,
            granted,
          });
          if (granted && !finished?.ok) {
            throw new Error(finished?.error || "保存镜像失败");
          }
        }
      }
      if (!granted) {
        throw new Error("未授权镜像站点。请重试并在浏览器提示中选择允许。");
      }
      showMirrors(mirrors);
      showStatus("镜像设置已保存。已打开的镜像页面请刷新。");
    } catch (error) {
      showStatus(error.message, true);
    } finally {
      fields.disabled = false;
    }
  });

  void initialize();
})();
