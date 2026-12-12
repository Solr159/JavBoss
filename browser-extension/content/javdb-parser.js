(function exposeJavDBParser(root, factory) {
  const parser = factory();
  root.JavBossJavDBParser = parser;
  if (typeof module === "object" && module.exports) module.exports = parser;
})(
  typeof globalThis !== "undefined" ? globalThis : this,
  function createJavDBParser() {
    function cleanText(value) {
      return String(value || "")
        .replace(/\s+/g, " ")
        .trim();
    }

    function normalizeLabel(value) {
      return cleanText(value).replace(/[：:]/g, "").toLowerCase();
    }

    function uniqueTexts(elements) {
      const seen = new Set();
      const values = [];
      for (const element of elements) {
        const value = cleanText(element.textContent);
        if (!value || seen.has(value)) continue;
        seen.add(value);
        values.push(value);
      }
      return values;
    }

    function fieldBlock(document, labels) {
      const expected = new Set(labels.map(normalizeLabel));
      return [
        ...document.querySelectorAll(".movie-panel-info .panel-block"),
      ].find((block) =>
        expected.has(
          normalizeLabel(block.querySelector("strong")?.textContent),
        ),
      );
    }

    function fieldText(document, labels) {
      return cleanText(
        fieldBlock(document, labels)?.querySelector(".value")?.textContent,
      );
    }

    function fieldLinks(document, labels, hrefPrefix = "") {
      const block = fieldBlock(document, labels);
      if (!block) return [];
      const selector = hrefPrefix
        ? `.value a[href^="${hrefPrefix}"]`
        : ".value a";
      return uniqueTexts(block.querySelectorAll(selector));
    }

    function elementHasClass(element, className) {
      if (element?.classList?.contains?.(className)) return true;
      return cleanText(element?.getAttribute?.("class"))
        .split(" ")
        .includes(className);
    }

    function actorGender(link) {
      // Current JavDB pages may leave male links entirely unmarked.
      if (elementHasClass(link, "actor-female")) return "female";
      if (elementHasClass(link, "actor-male")) return "male";

      const symbol = link?.nextElementSibling;
      if (elementHasClass(symbol, "symbol")) {
        if (elementHasClass(symbol, "female")) return "female";
        if (elementHasClass(symbol, "male")) return "male";
      }
      const text = cleanText(symbol?.textContent);
      if (text === "♀") return "female";
      if (text === "♂") return "male";
      return "";
    }

    function fieldActressLinks(document) {
      const block = fieldBlock(document, ["演員", "演员", "出演者"]);
      if (!block) return [];
      return uniqueTexts(
        [...block.querySelectorAll('.value a[href^="/actors/"]')].filter(
          (link) => actorGender(link) === "female",
        ),
      );
    }

    function resolvedURL(document, pageURL, selector, attribute) {
      const value = document.querySelector(selector)?.getAttribute(attribute);
      if (!value) return "";
      try {
        const resolved = new URL(value, pageURL);
        return resolved.protocol === "http:" || resolved.protocol === "https:"
          ? resolved.href
          : "";
      } catch {
        return "";
      }
    }

    function normalizeCode(value) {
      return cleanText(value)
        .replace(/[^a-z0-9]/gi, "")
        .toUpperCase();
    }

    function assistedNavigationRequest(storedRequest) {
      if (!storedRequest || typeof storedRequest !== "object") return null;
      const target = cleanText(storedRequest.target);
      const code = cleanText(storedRequest.code);
      if (!["movie", "idol", "series", "studio"].includes(target) || !code) {
        return null;
      }
      return {
        code,
        name: cleanText(storedRequest.name),
        target,
      };
    }

    function assistRequest(pageURL, storedRequest) {
      const request = assistedNavigationRequest(storedRequest);
      if (!request) return null;
      try {
        return { ...request, url: new URL(String(pageURL || "")) };
      } catch {
        return null;
      }
    }

    function assistedCodeSearchURL(request) {
      const searchURL = new URL("/search", request.url.origin);
      searchURL.searchParams.set("q", request.code);
      searchURL.searchParams.set("f", "all");
      return searchURL.href;
    }

    function exactMovieResultURL(document, request) {
      const wantCode = normalizeCode(request.code);
      if (!wantCode) return "";

      const matches = new Set();
      for (const item of document.querySelectorAll(".movie-list .item")) {
        const code = normalizeCode(
          item.querySelector(".video-title strong")?.textContent,
        );
        if (code !== wantCode) continue;

        const href = item.querySelector("a[href]")?.getAttribute("href");
        if (!href) continue;
        try {
          const resolved = new URL(href, request.url);
          if (
            resolved.origin === request.url.origin &&
            /^\/v\/[^/]+\/?$/.test(resolved.pathname)
          ) {
            resolved.hash = "";
            matches.add(resolved.href);
          }
        } catch {
          // Ignore malformed result links and leave the search page visible.
        }
      }
      return matches.size === 1 ? [...matches][0] : "";
    }

    function detailTargetConfig(target) {
      switch (target) {
        case "idol":
          return {
            labels: ["演員", "演员", "出演者"],
            path: /^\/actors\/[^/]+\/?$/,
          };
        case "series":
          return {
            labels: ["系列", "シリーズ", "Series"],
            path: /^\/series\/[^/]+\/?$/,
          };
        case "studio":
          return {
            labels: ["片商", "メーカー", "Maker"],
            path: /^\/makers\/[^/]+\/?$/,
          };
        default:
          return null;
      }
    }

    function isAssistedNavigationTargetURL(pageURL, storedRequest) {
      const request = assistRequest(pageURL, storedRequest);
      if (!request) return false;
      if (request.target === "movie") {
        return /^\/v\/[^/]+\/?$/.test(request.url.pathname);
      }
      return Boolean(
        detailTargetConfig(request.target)?.path.test(request.url.pathname),
      );
    }

    function detailTargetURL(document, request) {
      const config = detailTargetConfig(request.target);
      const block = config ? fieldBlock(document, config.labels) : null;
      if (!block) return "";

      const candidates = [];
      const exact = [];
      const seen = new Set();
      for (const link of block.querySelectorAll(".value a[href]")) {
        if (request.target === "idol" && actorGender(link) === "male") continue;
        const name = cleanText(link.textContent);
        const href = link.getAttribute("href");
        if (!href) continue;
        try {
          const resolved = new URL(href, request.url);
          if (
            resolved.origin !== request.url.origin ||
            !config.path.test(resolved.pathname)
          ) {
            continue;
          }
          resolved.search = "";
          resolved.hash = "";
          if (seen.has(resolved.href)) continue;
          seen.add(resolved.href);
          candidates.push(resolved.href);
          if (request.name && name === request.name) exact.push(resolved.href);
        } catch {
          // Ignore malformed detail links and keep the movie page visible.
        }
      }

      if (exact.length === 1) return exact[0];
      return candidates.length === 1 ? candidates[0] : "";
    }

    function findAssistedNavigationURL(document, pageURL, storedRequest) {
      const request = assistRequest(pageURL, storedRequest);
      if (!request) return "";

      if (request.url.pathname === "/search") {
        const currentCode = normalizeCode(request.url.searchParams.get("q"));
        const currentType = request.url.searchParams.get("f") || "all";
        if (
          currentType !== "all" ||
          currentCode !== normalizeCode(request.code)
        ) {
          return assistedCodeSearchURL(request);
        }
        return exactMovieResultURL(document, request);
      }

      if (/^\/v\/[^/]+\/?$/.test(request.url.pathname)) {
        return request.target === "movie"
          ? ""
          : detailTargetURL(document, request);
      }
      return "";
    }

    function parse(document, pageURL) {
      const code = fieldText(document, ["番號", "番号"]).toUpperCase();
      const title =
        cleanText(
          document.querySelector(".video-detail .origin-title")?.textContent,
        ) ||
        cleanText(
          document.querySelector(".video-detail .current-title")?.textContent,
        );
      if (!code || !title) return null;

      const dateText = fieldText(document, ["日期", "発売日"]);
      const duration = Number.parseInt(
        fieldText(document, ["時長", "时长", "収録時間"]),
        10,
      );
      const tags = fieldLinks(document, ["類別", "类别", "ジャンル"], "/tags");
      const headingMarker = cleanText(
        document.querySelector(".video-detail > h2 strong:not(.current-title)")
          ?.textContent,
      );
      const tagBlock = fieldBlock(document, ["類別", "类别", "ジャンル"]);

      return {
        code,
        title,
        studio: fieldLinks(document, ["片商", "メーカー", "Maker"])[0] || "",
        series: fieldLinks(document, ["系列", "シリーズ", "Series"])[0] || "",
        release_date:
          dateText
            .match(/\d{4}[-/]\d{2}[-/]\d{2}/)?.[0]
            ?.replaceAll("/", "-") || "",
        duration_min:
          Number.isFinite(duration) && duration >= 0 ? duration : null,
        tags,
        actors: fieldActressLinks(document),
        cover_url:
          resolvedURL(document, pageURL, ".video-cover", "src") ||
          resolvedURL(document, pageURL, ".column-video-cover a", "href"),
        is_uncensored:
          /(?:無碼|无码|uncensored|無修正)/i.test(headingMarker) ||
          Boolean(
            tagBlock?.querySelector('.value a[href*="/tags/uncensored"]'),
          ),
        source_name: "JavDB",
        source_url: String(pageURL || ""),
      };
    }

    return {
      assistedNavigationRequest,
      cleanText,
      findAssistedNavigationURL,
      isAssistedNavigationTargetURL,
      normalizeCode,
      normalizeLabel,
      parse,
    };
  },
);
