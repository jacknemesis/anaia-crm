// Recibe las notificaciones con la app cerrada. No guarda páginas ni datos:
// las cuentas siempre se leen del servidor.
self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));

self.addEventListener("push", (e) => {
  let a = {};
  try { a = e.data.json(); } catch { /* sin contenido */ }
  e.waitUntil((async () => {
    await self.registration.showNotification(a.titulo || "Anaia", {
      body: a.texto || "", icon: "/icon-192.png", badge: "/icon-192.png", tag: a.clave, lang: "es", requireInteraction: true, data: a.ruta || "",
    });
    for (const c of await self.clients.matchAll({ type: "window" })) c.postMessage("aviso");
  })());
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const ruta = /^[a-z0-9/-]*$/.test(e.notification.data) ? e.notification.data : "";
  e.waitUntil((async () => {
    const [c] = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
    if (!c) return self.clients.openWindow("/#/" + ruta);
    c.postMessage({ ir: ruta });
    return c.focus();
  })());
});
