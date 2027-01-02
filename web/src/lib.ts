// Utilidades compartidas: creación de nodos, formato de pesos, API y hojas modales.
import { icon } from "./icons";

type Attrs = Record<string, any>;
type Child = Node | string | number | false | null | undefined | Child[];

export function h<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: Attrs = {}, ...kids: Child[]): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith("on") && typeof v === "function") el.addEventListener(k.slice(2).toLowerCase(), v);
    else if (k === "class") el.className = v;
    else if (k === "html") el.innerHTML = v;
    else if (k in el && typeof v !== "string") (el as any)[k] = v;
    else el.setAttribute(k, v === true ? "" : String(v));
  }
  append(el, kids);
  return el;
}

function append(el: Node, kids: Child[]) {
  for (const k of kids) {
    if (k === null || k === undefined || k === false) continue;
    if (Array.isArray(k)) append(el, k);
    else el.appendChild(k instanceof Node ? k : document.createTextNode(String(k)));
  }
}

export function frag(...kids: Child[]): DocumentFragment {
  const f = document.createDocumentFragment();
  append(f, kids);
  return f;
}

// ---------- formato ----------

const nf = new Intl.NumberFormat("es-CO", { maximumFractionDigits: 0 });
export const pesos = (n: number) => (n < 0 ? "−$" : "$") + nf.format(Math.abs(n));
export const firmado = (n: number) => (n > 0 ? "+" : "") + pesos(n);

const meses = ["enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"];
export function nombreMes(mes: string): string {
  const [y, m] = mes.split("-").map(Number);
  return `${meses[m - 1].replace(/^./, (c) => c.toUpperCase())} ${y}`;
}
export function mesCorto(mes: string): string {
  return meses[Number(mes.split("-")[1]) - 1];
}
export function moverMes(mes: string, d: number): string {
  const [y, m] = mes.split("-").map(Number);
  const t = new Date(Date.UTC(y, m - 1 + d, 1));
  return `${t.getUTCFullYear()}-${String(t.getUTCMonth() + 1).padStart(2, "0")}`;
}
export function fechaLarga(f: string): string {
  const [y, m, d] = f.split("-").map(Number);
  const t = new Date(y, m - 1, d);
  const s = t.toLocaleDateString("es-CO", { weekday: "long", day: "numeric", month: "long" });
  return s.charAt(0).toUpperCase() + s.slice(1);
}
export const mesDe = (fecha: string) => fecha.slice(0, 7);

/** Convierte lo que se escribe ("350.000", "350000") en número. */
export function leerPesos(v: string): number {
  const n = parseInt(v.replace("−", "-").replace(/[^\d-]/g, ""), 10);
  return isNaN(n) ? 0 : n;
}

/** Campo de pesos que se formatea mientras se escribe. */
export function inputPesos(attrs: Attrs = {}, valor?: number): HTMLInputElement {
  const el = h("input", { inputmode: "numeric", autocomplete: "off", placeholder: "$0", ...attrs });
  if (valor) el.value = pesos(valor);
  el.addEventListener("input", () => {
    const n = leerPesos(el.value);
    el.value = n ? pesos(n) : "";
  });
  return el;
}

/** Campo de PIN que no es "contraseña" para el navegador: así no lo rellena solo.
 * Avisa si se escribe algo que no es número en vez de recortarlo en silencio. */
export function inputPIN(id: string, placeholder: string, visible = false) {
  const el = h("input", { id, inputmode: "numeric", type: "text", autocomplete: "off", autocapitalize: "none", spellcheck: "false", "data-1p-ignore": true, "data-lpignore": "true", placeholder, class: visible ? "" : "oculto" });
  const ver = h("button", { type: "button", class: "pill sm", onclick: () => { ver.textContent = el.classList.toggle("oculto") ? "Ver" : "Ocultar"; el.focus(); } }, visible ? "Ocultar" : "Ver");
  return { el, ver };
}

/** Los dos campos para poner un PIN nuevo: visible y repetido. */
export function pinNuevo(sinCambio = false) {
  const a = inputPIN("u-p", sinCambio ? "Sin cambio" : "6 a 8 números", true);
  const b = inputPIN("u-p2", "Otra vez", true);
  return {
    campos: [
      h("div", { class: "field" }, h("label", { for: "u-p" }, sinCambio ? "Nuevo PIN" : "PIN"), a.el, a.ver),
      h("div", { class: "field" }, h("label", { for: "u-p2" }, "Repite el PIN"), b.el, b.ver),
    ],
    /** Devuelve el PIN o lanza el motivo por el que no sirve. */
    leer(): string {
      const p = a.el.value.trim(), q = b.el.value.trim();
      if (!p && !q && sinCambio) return "";
      if (!/^\d{6,8}$/.test(p)) throw new Error(`El PIN va de 6 a 8 números. Escribiste ${p.length}${/^\d*$/.test(p) ? "" : " caracteres y no todos son números"}.`);
      if (p !== q) throw new Error("Los dos PIN no son iguales. Revísalos.");
      return p;
    },
  };
}

// ---------- API ----------

export class ApiError extends Error {
  constructor(public status: number, msg: string) { super(msg); }
}

export async function api<T = any>(method: string, path: string, body?: any): Promise<T> {
  const init: RequestInit = { method, credentials: "same-origin", headers: {} };
  if (body instanceof FormData) init.body = body;
  else if (body !== undefined) {
    init.body = JSON.stringify(body);
    (init.headers as any)["Content-Type"] = "application/json";
  }
  let res: Response;
  try {
    res = await fetch(path, init);
  } catch {
    throw new ApiError(0, "Sin conexión con el servidor. Revisa el internet y vuelve a intentar.");
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    if (res.status === 401 && path !== "/api/login") window.dispatchEvent(new Event("anaia:logout"));
    throw new ApiError(res.status, data.error || `Error ${res.status}`);
  }
  return data as T;
}

// ---------- movimiento ----------

const quieto = () => document.hidden || matchMedia("(prefers-reduced-motion: reduce)").matches;
const previas = new Map<string, number>();
export const olvidarCifras = () => previas.clear();

/** Una cifra que corre desde su valor anterior hasta el nuevo. La clave dice
 * cuál es, para que al cambiar de mes se vea subir o bajar. */
export function cifra(n: number, clave: string, fmt: (n: number) => string = pesos) {
  const de = previas.get(clave) ?? 0;
  const conocida = previas.has(clave);
  previas.set(clave, n);
  const el = h("span", { class: "num cifra" }, fmt(n));
  if (de === n || quieto()) return el;
  el.textContent = fmt(de);
  let t0 = 0, fin = false;
  const terminar = () => { fin = true; el.textContent = fmt(n); };
  const paso = (t: number) => {
    if (fin) return;
    if (el.isConnected) {
      if (!t0) { t0 = t; if (conocida) el.classList.add(n > de ? "sube" : "baja"); }
      const x = Math.min(1, (t - t0) / 850);
      if (x === 1) return terminar();
      el.textContent = fmt(Math.round(de + (n - de) * (1 - Math.pow(1 - x, 4))));
    }
    requestAnimationFrame(paso);
  };
  requestAnimationFrame(paso);
  setTimeout(terminar, 2500); // pase lo que pase, termina en el valor real
  return el;
}

/** Una onda de luz donde se toca. */
export function ondas() {
  document.addEventListener("pointerdown", (e) => {
    const b = (e.target as Element).closest?.<HTMLElement>("button.row, .cat, .kpi, .mosaico button, .pill, .btn2, .person, .bol, .evento");
    if (!b || (b as HTMLButtonElement).disabled || quieto()) return;
    const r = b.getBoundingClientRect(), z = Math.max(r.width, r.height) * 2;
    const o = h("span", { class: "onda", "aria-hidden": "true", style: `width:${z}px;height:${z}px;left:${e.clientX - r.left - z / 2}px;top:${e.clientY - r.top - z / 2}px` });
    b.appendChild(o);
    setTimeout(() => o.remove(), 620);
  });
}

// ---------- avisos y hojas ----------

export function toast(msg: string, err = false) {
  document.querySelectorAll(".toast").forEach((t) => t.remove());
  const t = h("div", { class: "toast" + (err ? " err" : ""), role: err ? "alert" : "status" }, msg);
  document.body.appendChild(t);
  setTimeout(() => { t.classList.add("sale"); setTimeout(() => t.remove(), 220); }, err ? 4800 : 2600);
}

export function sheet(titulo: string, contenido: Node, onClose?: () => void): () => void {
  const prevFocus = document.activeElement as HTMLElement | null;
  let cerrada = false;
  const close = () => {
    if (cerrada) return;
    cerrada = true;
    scrim.classList.add("sale");
    scrim.style.pointerEvents = "none";
    setTimeout(() => scrim.remove(), 220);
    document.removeEventListener("keydown", esc);
    prevFocus?.focus();
    onClose?.();
  };
  const esc = (e: KeyboardEvent) => e.key === "Escape" && close();
  const box = h("div", { class: "sheet", role: "dialog", "aria-modal": "true", "aria-label": titulo },
    h("div", { class: "grab" }),
    h("div", { class: "bar-h" }, h("h2", {}, titulo), h("button", { class: "x", "aria-label": "Cerrar", onclick: close }, icon("x"))),
    contenido,
  );
  // Desde el tirador se puede bajar con el dedo.
  const grab = box.querySelector<HTMLElement>(".grab")!;
  grab.addEventListener("pointerdown", (e) => {
    grab.setPointerCapture(e.pointerId);
    const y0 = e.clientY;
    let dy = 0;
    box.style.animation = "none"; box.style.transition = "none";
    const mover = (m: PointerEvent) => { dy = Math.max(0, m.clientY - y0); box.style.transform = `translateY(${dy}px)`; };
    const soltar = () => {
      grab.removeEventListener("pointermove", mover);
      box.style.transition = "transform .3s cubic-bezier(.2,.8,.2,1)";
      box.style.transform = dy > 110 ? "translateY(100%)" : "";
      if (dy > 110) close();
    };
    grab.addEventListener("pointermove", mover);
    grab.addEventListener("pointerup", soltar, { once: true });
    grab.addEventListener("pointercancel", soltar, { once: true });
  });
  const scrim = h("div", { class: "scrim", onclick: (e: Event) => e.target === scrim && close() }, box);
  document.body.appendChild(scrim);
  document.addEventListener("keydown", esc);
  setTimeout(() => (box.querySelector("input,select,button:not(.x)") as HTMLElement | null)?.focus(), 60);
  return close;
}

export function tile(nombre: string, color: string, lg = false) {
  return h("span", { class: `ico ${color}${lg ? " lg" : ""}`, "aria-hidden": "true" }, icon(nombre));
}

export function selectorMes(mes: string, onChange: (m: string) => void, max?: string) {
  return h("div", { class: "month" },
    h("button", { "aria-label": "Mes anterior", onclick: () => onChange(moverMes(mes, -1)) }, icon("left")),
    h("span", { "aria-live": "polite" }, nombreMes(mes)),
    h("button", { "aria-label": "Mes siguiente", disabled: !!max && mes >= max, onclick: () => onChange(moverMes(mes, 1)) }, icon("right")),
  );
}

export function seg<T extends string>(opciones: [T, string][], actual: T | "", onChange: (v: T) => void, label: string) {
  const el = h("div", { class: "seg", role: "group", "aria-label": label });
  el.style.setProperty("--n", String(opciones.length));
  const marcar = (v: T | "") => {
    const i = opciones.findIndex(([x]) => x === v);
    el.classList.toggle("nada", i < 0);
    el.style.setProperty("--i", String(Math.max(0, i)));
    el.querySelectorAll("button").forEach((b, j) => b.setAttribute("aria-pressed", String(i === j)));
  };
  for (const [v, txt] of opciones) el.appendChild(h("button", { type: "button", onclick: () => { marcar(v); onChange(v); } }, txt));
  marcar(actual);
  return el;
}

/** Lleva la pastilla de vidrio de un menú hasta el elemento elegido. */
export function moverLente(cont: HTMLElement) {
  let l = cont.querySelector<HTMLElement>(":scope > .lente");
  if (!l) { l = h("span", { class: "lente", "aria-hidden": "true" }); cont.prepend(l); }
  const a = cont.querySelector<HTMLElement>('[aria-current="page"]');
  if (!a || !a.offsetWidth) { l.classList.remove("lista"); return; }
  const c = cont.getBoundingClientRect(), b = a.getBoundingClientRect();
  const primera = !l.classList.contains("lista");
  if (primera) l.style.transition = "none";
  l.style.width = `${b.width}px`; l.style.height = `${b.height}px`;
  l.style.transform = `translate(${b.left - c.left - cont.clientLeft + cont.scrollLeft}px, ${b.top - c.top - cont.clientTop + cont.scrollTop}px)`;
  l.classList.add("lista");
  if (primera) { void l.offsetWidth; l.style.transition = ""; }
}

export const plural = (n: number, uno: string, varios: string) => `${n} ${n === 1 ? uno : varios}`;
export const diaCorto = (f: string) => new Date(f + "T12:00:00").toLocaleDateString("es-CO", { day: "numeric", month: "short" });

export function empty(ico: string, color: string, titulo: string, texto: string) {
  return h("div", { class: "empty" }, tile(ico, color, true), h("b", {}, titulo), texto);
}

/** Abre una página de Google preguntando antes con qué cuenta: si no, entra a la primera del navegador. */
export const conCuentaGoogle = (url: string) => "https://accounts.google.com/AccountChooser?continue=" + encodeURIComponent(url);
