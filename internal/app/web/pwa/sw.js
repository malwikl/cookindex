const shell = "cookindex-shell-v64";
const copies = "myrecipes-copies-v1";
const assets = ["/offline", "/bootstrap.css", "/style.css", "/tokens.css", "/epilogue.woff2",
  "/app.js", "/menu.js", "/browse.js", "/cook.js", "/editor.js", "/timer.js",
  "/favicon.ico", "/apple-touch-icon.png", "/app-192.png", "/app-512.png", "/manifest.webmanifest",
  "/ui/app.css", "/ui/app.js", "/ui/swipeout.css", "/ui/swipeout.js", "/ui/dialog.css", "/ui/dialog.js", "/ui/refresh.css", "/ui/refresh.js", "/ui/overlay.css", "/ui/overlay.js", "/ui/list.css", "/ui/list.js", "/ui/list-components.js", "/ui/fields.css", "/ui/toolbar.css", "/ui/toolbar.js", "/ui/navigation.js", "/ui/navigation.css", "/ui/icons.svg", "/shared-pages.css", "/library.css", "/settings.js", "/toolbar.css", "/cookbooks.js"];
const recipeRoute = /^\/(recipes|cook)\/([A-Za-z0-9_-]+)$/;
let pending = Promise.resolve();

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(shell).then((cache) => cache.addAll(assets)).then(() => self.skipWaiting()));
});
self.addEventListener("activate", (event) => {
  event.waitUntil(caches.keys().then((keys) => Promise.all(keys
    .filter((key) => (key.startsWith("myrecipes-shell-") || key.startsWith("cookindex-shell-")) && key !== shell)
    .map((key) => caches.delete(key)))).then(() => self.clients.claim()));
});

const copyURL = (key) => new URL("/offline-copy/" + key, self.location.origin).href;

async function remember(url, title) {
  const match = recipeRoute.exec(url.pathname);
  if (!match) return;
  const key = match[2];
  const params = new URLSearchParams();
  for (const name of ["scale", "units", "current_units"]) {
    if (url.searchParams.has(name)) params.set(name, url.searchParams.get(name));
  }
  params.set("offline-copy", "1");
  const [detail, cook] = await Promise.all(["recipes", "cook"].map(async (view) => {
    const response = await fetch("/" + view + "/" + key + "?" + params, {cache: "no-store"});
    if (!response.ok || response.redirected || !response.headers.get("Content-Type")?.includes("text/html")) {
      throw new Error("Recipe copy unavailable");
    }
    return response.text();
  }));
  if (detail.length + cook.length > 1024 * 1024) return;
  const cache = await caches.open(copies);
  await cache.put(copyURL(key), Response.json({key, title, detail, cook, opened: Date.now()}));
  const records = await readCopies(cache);
  await Promise.all(records.slice(20).map(({key}) => cache.delete(copyURL(key))));
}
async function readCopies(cache) {
  const requests = await cache.keys();
  const records = await Promise.all(requests.map(async (request) => (await cache.match(request))?.json()));
  return records.filter(Boolean).sort((a, b) => b.opened - a.opened);
}
self.addEventListener("message", (event) => {
  if (!["remember", "clear", "forget"].includes(event.data?.type)) return;
  pending = pending.catch(() => {}).then(async () => {
    if (event.data.type === "clear") {
      await caches.delete(copies);
    } else if (event.data.type === "forget") {
      if (/^[A-Za-z0-9_-]+$/.test(event.data.key)) {
        await (await caches.open(copies)).delete(copyURL(event.data.key));
      }
    } else {
      const url = new URL(event.data.url, self.location.origin);
      if (url.origin === self.location.origin) await remember(url, event.data.title);
    }
  });
  event.waitUntil(pending.then(() => event.ports[0]?.postMessage(true), () => event.ports[0]?.postMessage(false)));
});

async function serve(request, url) {
  if (url.pathname === "/offline-list") {
    await pending.catch(() => {});
    const records = await readCopies(await caches.open(copies));
    return Response.json(records.map(({key, title}) => ({key, title})));
  }
  const staticAsset = assets.includes(url.pathname) && !url.search;
  try {
    return await fetch(request);
  } catch {
    if (staticAsset) return (await (await caches.open(shell)).match(url.pathname)) || Response.error();
    if (url.searchParams.has("theme") || url.searchParams.has("lang") || url.searchParams.has("grouping")) return Response.error();
    const match = recipeRoute.exec(url.pathname);
    if (match) {
      const response = await (await caches.open(copies)).match(copyURL(match[2]));
      if (response) {
        const record = await response.json();
        return new Response(match[1] === "cook" ? record.cook : record.detail, {
          headers: {"Content-Type": "text/html; charset=utf-8"},
        });
      }
    }
    return (await (await caches.open(shell)).match("/offline")) || Response.error();
  }
}
self.addEventListener("fetch", (event) => {
  const {request} = event;
  const url = new URL(request.url);
  if (request.method !== "GET" || url.origin !== self.location.origin) return;
  if (assets.includes(url.pathname) || url.pathname === "/offline-list" ||
      request.mode === "navigate" || request.headers.get("X-Recipes-Navigation") === "1") {
    event.respondWith(serve(request, url));
  }
});
