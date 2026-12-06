globalThis.JavBossMetadataSites = (() => {
  const sites = {
    javdb: { name: "JavDB", origin: "https://javdb.com" },
    javbus: { name: "JavBus", origin: "https://www.javbus.com" },
    javlibrary: { name: "JavLibrary", origin: "https://www.javlibrary.com" },
    avsox: { name: "AVSOX", origin: "https://avsox.shop" },
  };
  const settingsKey = "javboss:metadata-mirrors";
  const byOrigin = new Map(
    Object.entries(sites).map(([id, site]) => [site.origin, id]),
  );

  function validateMirrors(values) {
    const mirrors = {};
    const used = new Map(byOrigin);
    for (const [id, site] of Object.entries(sites)) {
      const value = String(values?.[id] ?? "").trim();
      if (!value) continue;
      const url = parseURL(value);
      if (
        !url ||
        !/^https:\/\//i.test(value) ||
        url.port ||
        !/^[a-z0-9.-]+$/i.test(url.hostname) ||
        url.href !== `${url.origin}/`
      ) {
        throw new Error(`${site.name} 请填写 HTTPS 域名，省略端口、路径和参数`);
      }
      if (url.origin === site.origin) continue;
      if (used.has(url.origin))
        throw new Error(`${site.name} 的地址已被其他站点使用`);
      used.set(url.origin, id);
      mirrors[id] = url.origin;
    }
    return mirrors;
  }

  function parseURL(value) {
    try {
      return new URL(value);
    } catch {
      return null;
    }
  }

  async function loadMirrors() {
    const stored = await chrome.storage.local.get(settingsKey);
    return validateMirrors(stored[settingsKey]);
  }

  return {
    sites,
    byOrigin,
    settingsKey,
    parseURL,
    validateMirrors,
    loadMirrors,
  };
})();
