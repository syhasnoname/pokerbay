// Only immutable Vite assets, never navigation, invitations or game data.
const cacheName = "pokerbay-ui-1"
const asset = /^\/assets\/[\w-]+-[\w-]+\.(js|css|svg)$/
self.addEventListener("install", (event) =>
  event.waitUntil(
    (async () => {
      const page = await (await fetch("/", { cache: "no-store" })).text()
      const paths = [...page.matchAll(/(?:src|href)="([^"]+)"/g)]
        .map((m) => m[1])
        .filter((p) => asset.test(p))
      await (await caches.open(cacheName)).addAll([...new Set(paths)])
    })(),
  ),
)
self.addEventListener("fetch", (event) => {
  const url = new URL(event.request.url)
  if (
    url.origin !== location.origin ||
    url.search ||
    event.request.method !== "GET" ||
    !asset.test(url.pathname)
  )
    return
  event.respondWith(
    (async () => {
      const cache = await caches.open(cacheName)
      const hit = await cache.match(event.request)
      if (hit) return hit
      const response = await fetch(event.request)
      if (response.ok && !response.redirected) await cache.put(event.request, response.clone())
      return response
    })(),
  )
})
