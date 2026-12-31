// Avisos: tarjetas que entran por la derecha y se quedan hasta cerrarlas, la
// pantalla con todos y las notificaciones del equipo (con la app cerrada).
import { h, api, tile, toast, empty } from "./lib";
import { icon } from "./icons";

interface Aviso { id: number; tipo: string; titulo: string; texto: string; ruta: string; visto: boolean; creado: string }
const estilo: Record<string, [string, string]> = { banco: ["bank", "sky"], grupo: ["list", "mint"], cita: ["calendar", "rose"], problema: ["alert", "peach"] };

let pila: HTMLElement | null = null, reloj = 0;
const mostrados = new Set<number>();
let sinVer: Aviso[] = [];

export function iniciarAvisos() {
  detenerAvisos();
  pila = h("div", { class: "avisos", role: "region", "aria-label": "Avisos nuevos", "aria-live": "polite" });
  document.body.appendChild(pila);
  traer();
  reloj = window.setInterval(() => { if (!document.hidden) traer(); }, 30000);
  document.addEventListener("visibilitychange", alVolver);
  // Quien entra en este equipo es quien recibe sus notificaciones.
  equipo().then((s) => s && api("POST", "/api/push", s.toJSON())).catch(() => {});
}
export function detenerAvisos() {
  clearInterval(reloj);
  document.removeEventListener("visibilitychange", alVolver);
  pila?.remove(); pila = null;
  mostrados.clear(); sinVer = [];
}
const alVolver = () => { if (!document.hidden) traer(); };

async function traer() {
  const mia = pila;
  let xs: Aviso[];
  try { xs = await api("GET", "/api/avisos"); } catch { return; }
  if (!mia || mia !== pila) return;
  sinVer = xs.filter((a) => !a.visto);
  contar();
  if (location.hash.startsWith("#/avisos")) {
    if (sinVer.some((a) => !mostrados.has(a.id))) window.dispatchEvent(new Event("anaia:refresh"));
    return;
  }
  const caben = innerWidth < 900 ? 1 : 4;
  const nuevos = sinVer.filter((a) => !mostrados.has(a.id));
  nuevos.forEach((a) => mostrados.add(a.id));
  for (const a of nuevos.slice(0, caben).reverse()) pila.prepend(tarjeta(a));
  const cartas = pila.querySelectorAll<HTMLElement>(".aviso:not(.sale)");
  cartas.forEach((c, i) => { if (i >= caben) c.remove(); });
  resto();
}

/** "y 3 más" debajo de las tarjetas. */
function resto() {
  if (!pila) return;
  pila.querySelector(".resto")?.remove();
  const n = sinVer.length - pila.querySelectorAll(".aviso:not(.sale)").length;
  if (n > 0 && pila.querySelector(".aviso:not(.sale)")) pila.append(h("button", { class: "pill sm resto", onclick: () => (location.hash = "#/avisos") }, `Ver ${n} más`));
}

function contar() {
  document.querySelectorAll<HTMLElement>(".globito").forEach((g) => { g.textContent = sinVer.length ? (sinVer.length > 9 ? "9+" : String(sinVer.length)) : ""; });
  (navigator as any).setAppBadge?.(sinVer.length)?.catch?.(() => {});
}

function tarjeta(a: Aviso) {
  const [ic, col] = estilo[a.tipo] ?? ["bell", "lav"];
  const fuera = () => {
    if (el.classList.contains("sale")) return;
    el.classList.add("sale");
    setTimeout(() => el.remove(), 320);
    sinVer = sinVer.filter((x) => x.id !== a.id);
    contar(); resto();
    api("POST", "/api/avisos/vistos", { id: a.id }).catch(() => {});
  };
  let movido = false;
  const el: HTMLElement = h("div", { class: "aviso" },
    h("button", { class: "cuerpo", onclick: () => { if (movido) return; fuera(); if (a.ruta) location.hash = `#/${a.ruta}`; } },
      tile(ic, col), h("span", { class: "txt" }, h("b", {}, a.titulo), h("small", {}, a.texto))),
    h("button", { class: "x", "aria-label": `Cerrar aviso: ${a.titulo}`, onclick: fuera }, icon("x")));
  // También se cierra arrastrándola a la derecha.
  el.addEventListener("pointerdown", (e) => {
    const x0 = e.clientX;
    let dx = 0;
    movido = false;
    const mover = (m: PointerEvent) => {
      dx = Math.max(0, m.clientX - x0);
      if (dx > 6) { movido = true; el.style.transition = "none"; el.style.transform = `translateX(${dx}px)`; el.style.opacity = String(1 - dx / 400); }
    };
    const soltar = () => {
      removeEventListener("pointermove", mover); removeEventListener("pointerup", soltar); removeEventListener("pointercancel", soltar);
      el.style.transition = el.style.transform = el.style.opacity = "";
      if (dx > 90) fuera();
    };
    addEventListener("pointermove", mover); addEventListener("pointerup", soltar); addEventListener("pointercancel", soltar);
  });
  return el;
}

// ---------- pantalla ----------

const cuando = (f: string) => {
  const m = Math.round((Date.now() - new Date(f).getTime()) / 60000);
  if (m < 1) return "Ahora";
  if (m < 60) return `Hace ${m} min`;
  if (m < 1440) return `Hace ${Math.round(m / 60)} h`;
  return new Date(f).toLocaleDateString("es-CO", { day: "numeric", month: "short" });
};

export async function vistaAvisos(root: HTMLElement) {
  const [xs, interruptor] = await Promise.all([api<Aviso[]>("GET", "/api/avisos"), seccionEquipo()]);
  root.replaceChildren(
    h("header", { class: "head" }, h("div", {}, h("h1", {}, "Avisos"), h("p", {}, "Lo que llegó del banco, del grupo y de la agenda"))),
    interruptor,
    h("h2", { class: "sec" }, "Últimos 30 días"),
    h("div", { class: "group" }, xs.length ? xs.map((a) => h("button", { class: "row" + (a.visto ? "" : " nuevo"), onclick: () => a.ruta && (location.hash = `#/${a.ruta}`) },
      tile(...(estilo[a.tipo] ?? ["bell", "lav"])), h("div", { class: "txt" }, h("div", { class: "t larga" }, a.titulo), h("div", { class: "s larga" }, a.texto)),
      h("span", { class: "hace" }, cuando(a.creado))))
      : empty("bell", "butter", "Todavía no hay avisos", "Aquí queda cada correo del banco, gasto del grupo y cita nueva.")));
  // Verlos aquí es haberlos visto.
  pila?.replaceChildren();
  xs.forEach((a) => mostrados.add(a.id));
  if (xs.some((a) => !a.visto)) await api("POST", "/api/avisos/vistos", { hasta: xs[0].id }).catch(() => {});
  sinVer = [];
  contar();
}

// ---------- notificaciones del equipo ----------

const soporta = () => "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
const equipo = async () => (soporta() ? (await navigator.serviceWorker.getRegistration())?.pushManager.getSubscription() ?? null : null);

/** Al salir, este equipo deja de recibir los avisos de esa persona. */
export async function soltarEquipo() {
  try {
    const s = await equipo();
    if (s) { await api("DELETE", "/api/push", s.toJSON()); await s.unsubscribe(); }
  } catch { /* al volver a entrar se corrige */ }
}

async function activar() {
  if ((await Notification.requestPermission()) !== "granted") throw new Error("El navegador no dio permiso. Actívalo en los ajustes de notificaciones de este equipo.");
  const { llave } = await api<{ llave: string }>("GET", "/api/push");
  const reg = await navigator.serviceWorker.ready;
  await (await reg.pushManager.getSubscription())?.unsubscribe();
  const bytes = Uint8Array.from(atob(llave.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
  const s = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: bytes })
    .catch(() => { throw new Error("Este equipo no pudo registrarse para recibir notificaciones. Inténtalo otra vez."); });
  await api("POST", "/api/push", s.toJSON());
}

async function seccionEquipo() {
  const grupo = h("div", { class: "group" });
  if (!soporta()) {
    const iphone = /iPhone|iPad/.test(navigator.userAgent);
    grupo.append(h("div", { class: "alert" }, tile("bell", "butter"), h("div", { class: "t" }, iphone
      ? "Para recibir avisos en el iPhone, abre esta página en Safari, toca Compartir y luego Agregar a inicio. Después entra desde ese ícono."
      : "Este navegador no recibe notificaciones.")));
    return grupo;
  }
  const sw = h("input", { type: "checkbox", class: "toggle", role: "switch", id: "av-eq", checked: !!(await equipo()) && Notification.permission === "granted" });
  const prueba = h("button", { class: "row plain", hidden: !sw.checked, onclick: async () => {
    try { await api("POST", "/api/push/prueba"); toast("Notificación enviada"); } catch (e: any) { toast(e.message, true); }
  } }, h("span", { class: "si" }, "Enviar una de prueba"));
  sw.addEventListener("change", async () => {
    sw.disabled = true;
    try {
      if (sw.checked) { await activar(); toast("Este equipo ya recibe avisos"); }
      else { await soltarEquipo(); toast("Este equipo ya no recibe avisos"); }
    } catch (e: any) { sw.checked = !sw.checked; toast(e.message, true); }
    sw.disabled = false;
    prueba.hidden = !sw.checked;
  });
  grupo.append(h("div", { class: "field" }, h("label", { for: "av-eq" }, "Avisarme en este equipo aunque la app esté cerrada"), sw), prueba);
  return grupo;
}

if (soporta()) {
  navigator.serviceWorker.register("/sw.js").catch(() => {});
  navigator.serviceWorker.addEventListener("message", (e) => {
    if (e.data?.ir !== undefined) location.hash = `#/${e.data.ir}`;
    else traer();
  });
}
