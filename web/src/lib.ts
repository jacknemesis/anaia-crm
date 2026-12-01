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
/** "2026-12-01" → "1 dic". */
export function fechaCorta(f?: string): string {
  if (!f) return "";
  const [, m, d] = f.split("-").map(Number);
  return `${d} ${meses[m - 1].slice(0, 3)}`;
}

/** Convierte lo que se escribe ("350.000", "350000") en número. */
export function leerPesos(v: string): number {
  const n = parseInt(v.replace(/[^\d-]/g, ""), 10);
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

// ---------- avisos y hojas ----------

export function toast(msg: string, err = false) {
  document.querySelectorAll(".toast").forEach((t) => t.remove());
  const t = h("div", { class: "toast" + (err ? " err" : ""), role: err ? "alert" : "status" }, msg);
  document.body.appendChild(t);
  setTimeout(() => t.remove(), err ? 4800 : 2600);
}

export function sheet(titulo: string, contenido: Node, onClose?: () => void): () => void {
  const prevFocus = document.activeElement as HTMLElement | null;
  const close = () => {
    scrim.remove();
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

export function seg<T extends string>(opciones: [T, string][], actual: T, onChange: (v: T) => void, label: string) {
  const el = h("div", { class: "seg", role: "group", "aria-label": label });
  for (const [v, txt] of opciones) {
    el.appendChild(h("button", { type: "button", "aria-pressed": String(v === actual), onclick: () => {
      el.querySelectorAll("button").forEach((b) => b.setAttribute("aria-pressed", "false"));
      el.querySelector(`[data-v="${v}"]`)?.setAttribute("aria-pressed", "true");
      onChange(v);
    }, "data-v": v }, txt));
  }
  return el;
}

export function empty(ico: string, color: string, titulo: string, texto: string) {
  return h("div", { class: "empty" }, tile(ico, color, true), h("b", {}, titulo), texto);
}

/** Mes tiene dos caras: el resumen y el hilo de movimientos. */
export function pestanasMes(actual: "resumen" | "movimientos") {
  return h("nav", { class: "seg2", "aria-label": "Vista del mes" },
    h("a", { href: "#/inicio", "aria-current": actual === "resumen" ? "page" : null }, "Resumen"),
    h("a", { href: "#/movimientos", "aria-current": actual === "movimientos" ? "page" : null }, "Movimientos"));
}
