// Íconos de trazo (24×24, 1.8 px), dibujados para esta app.
const P: Record<string, string> = {
  home: '<path d="M4 11.5 12 5l8 6.5V19a1 1 0 0 1-1 1h-4.5v-5h-5v5H5a1 1 0 0 1-1-1z"/>',
  list: '<path d="M8 7h12M8 12h12M8 17h12"/><circle cx="4.5" cy="7" r=".9"/><circle cx="4.5" cy="12" r=".9"/><circle cx="4.5" cy="17" r=".9"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  share: '<path d="M12 15V4.5M8 8.5l4-4 4 4"/><path d="M6 11.5v7A1.5 1.5 0 0 0 7.5 20h9a1.5 1.5 0 0 0 1.5-1.5v-7"/>',
  download: '<path d="M12 4.5V15M8 11l4 4 4-4"/><path d="M5 19.5h14"/>',
  cash: '<rect x="3" y="6.5" width="18" height="11" rx="2.2"/><circle cx="12" cy="12" r="2.6"/><path d="M6.5 9.5v5M17.5 9.5v5"/>',
  more: '<circle cx="5.5" cy="12" r="1.3"/><circle cx="12" cy="12" r="1.3"/><circle cx="18.5" cy="12" r="1.3"/>',
  bank: '<path d="M3.5 9.5 12 4.5l8.5 5"/><path d="M5.5 10v7.5M9.8 10v7.5M14.2 10v7.5M18.5 10v7.5M3.5 20h17"/>',
  card: '<rect x="3" y="5.5" width="18" height="13" rx="2.2"/><path d="M3 10h18M7 15h3"/>',
  wallet: '<path d="M4 7.5A2.5 2.5 0 0 1 6.5 5H17v3"/><rect x="4" y="8" width="16.5" height="11" rx="2.2"/><circle cx="16" cy="13.5" r="1.1"/>',
  arrowUp: '<path d="M12 19V6M6.5 11.5 12 6l5.5 5.5"/>',
  arrowDown: '<path d="M12 5v13M6.5 12.5 12 18l5.5-5.5"/>',
  swap: '<path d="M7 7h12l-3.5-3.5M17 17H5l3.5 3.5"/>',
  undo: '<path d="M9 7 4.5 11.5 9 16"/><path d="M5 11.5h9.5a5 5 0 0 1 0 10H12"/>',
  receipt: '<path d="M6 3.5h12v17l-2.4-1.5-2.4 1.5-2.4-1.5-2.4 1.5L6 20.5z"/><path d="M9 8.5h6M9 12h6"/>',
  pocket: '<path d="M5 5h14v6.5a7 7 0 0 1-14 0z"/><path d="M9 10l3 3 3-3"/>',
  lock: '<rect x="5" y="10.5" width="14" height="9.5" rx="2.2"/><path d="M8.5 10.5V8a3.5 3.5 0 0 1 7 0v2.5"/>',
  calendar: '<rect x="4" y="5.5" width="16" height="14.5" rx="2.2"/><path d="M4 10h16M8.5 3.5v4M15.5 3.5v4"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M12 3.5v2.2M12 18.3v2.2M20.5 12h-2.2M5.7 12H3.5M18 6l-1.6 1.6M7.6 16.4 6 18M18 18l-1.6-1.6M7.6 7.6 6 6"/>',
  heart: '<path d="M12 19.5s-7.5-4.5-7.5-10A4.2 4.2 0 0 1 12 7a4.2 4.2 0 0 1 7.5 2.5c0 5.5-7.5 10-7.5 10z"/>',
  check: '<path d="m5 12.5 4.5 4.5L19 7.5"/>',
  alert: '<path d="M12 4.5 21 19.5H3z"/><path d="M12 10v4M12 16.8v.2"/>',
  info: '<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 8v.2"/>',
  camera: '<path d="M4 8.5A1.5 1.5 0 0 1 5.5 7h2l1.5-2h6l1.5 2h2A1.5 1.5 0 0 1 20 8.5v9a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 17.5z"/><circle cx="12" cy="12.8" r="3.3"/>',
  left: '<path d="m14.5 6-6 6 6 6"/>',
  right: '<path d="m9.5 6 6 6-6 6"/>',
  x: '<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>',
  logout: '<path d="M14 4.5H6.5a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1H14M10 12h10M16.5 8.5 20 12l-3.5 3.5"/>',
  leaf: '<path d="M5 19c0-8 5-13 14-14-1 9-6 14-14 14z"/><path d="M5 19 13 11"/>',
  user: '<circle cx="12" cy="8.5" r="3.5"/><path d="M5 20c.8-3.8 3.6-5.5 7-5.5s6.2 1.7 7 5.5"/>',
  tag: '<path d="M4 12.5V5h7.5l8.5 8.5-7.5 7.5z"/><circle cx="8.3" cy="9.3" r="1.2"/>',
  nom: '<circle cx="9" cy="8" r="3.3"/><path d="M3.2 19.2c.7-3.2 3-4.9 5.8-4.9s5.1 1.7 5.8 4.9M15.8 5a3.2 3.2 0 0 1 0 6M17.8 14.5c1.6.6 2.6 2 2.9 4.2"/>',
  adm: '<rect x="4.5" y="3.5" width="15" height="17" rx="3"/><path d="M8.5 8.5h7M8.5 12h7M8.5 15.5h4"/>',
  ser: '<path d="M13 3 5.8 13h5.3l-1 8L18.2 11h-5.4z"/>',
  pub: '<path d="M4.5 10v4a1.4 1.4 0 0 0 1.4 1.4h1.5l8.6 4.3V4.3L7.4 8.6H5.9A1.4 1.4 0 0 0 4.5 10zM19 9.6a3.4 3.4 0 0 1 0 4.8"/>',
  arr: '<path d="M4 11 12 4.5l8 6.5v8.3a1.2 1.2 0 0 1-1.2 1.2H5.2A1.2 1.2 0 0 1 4 19.3z"/><circle cx="12" cy="13.3" r="1.9"/><path d="M12 15.2v2.8"/>',
  ins: '<path d="M9.3 3.5h5.4v2.7l2 2.4v10.2a1.7 1.7 0 0 1-1.7 1.7H9a1.7 1.7 0 0 1-1.7-1.7V8.6l2-2.4zM9.3 6.2h5.4M12 11.3c1.2 1.4 1.7 2.3 1.7 3a1.7 1.7 0 0 1-3.4 0c0-.7.5-1.6 1.7-3z"/>',
  gallery: '<rect x="3.5" y="4.5" width="17" height="15" rx="3"/><circle cx="9" cy="9.7" r="1.6"/><path d="m4 17 4.6-4.4 3.4 3 3-2.6 5 4.3"/>',
  eye: '<path d="M2.8 12S6.2 5.8 12 5.8 21.2 12 21.2 12 17.8 18.2 12 18.2 2.8 12 2.8 12z"/><circle cx="12" cy="12" r="2.8"/>',
  coins: '<ellipse cx="9.5" cy="7.5" rx="5.5" ry="2.7"/><path d="M4 7.5v4c0 1.5 2.5 2.7 5.5 2.7M4 11.5v4c0 1.5 2.5 2.7 5.5 2.7"/><ellipse cx="15.5" cy="14" rx="5.5" ry="2.7"/><path d="M10 14v3.5c0 1.5 2.5 2.7 5.5 2.7s5.5-1.2 5.5-2.7V14"/>',
  pie: '<path d="M12 3.5v8.5h8.5A8.5 8.5 0 1 1 12 3.5z"/><path d="M15 3.8a8.5 8.5 0 0 1 5.2 5.2H15z"/>',
  doc: '<path d="M7 3.5h7l4 4V19a1.5 1.5 0 0 1-1.5 1.5h-9.5A1.5 1.5 0 0 1 5.5 19V5A1.5 1.5 0 0 1 7 3.5z"/><path d="M14 3.5V8h4M9 13h6M9 16.5h4"/>',
  chat: '<path d="M5 5.5h14a1.5 1.5 0 0 1 1.5 1.5v8.5a1.5 1.5 0 0 1-1.5 1.5h-6.5L8 21v-3.5H5A1.5 1.5 0 0 1 3.5 16V7A1.5 1.5 0 0 1 5 5.5z"/>',
  scale: '<path d="M12 4v16M6 20h12M5 8h14M5 8l-2.5 6a2.5 2.5 0 0 0 5 0zM19 8l-2.5 6a2.5 2.5 0 0 0 5 0z"/>',
};

export function icon(name: string): SVGSVGElement {
  const t = document.createElement("template");
  t.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${P[name] ?? P.info}</svg>`;
  return t.content.firstChild as SVGSVGElement;
}

/** Ícono y color pastel de cada tipo de movimiento y cuenta. */
export const estiloTipo: Record<string, [string, string, string]> = {
  venta: ["arrowDown", "mint", "Venta"],
  abono: ["arrowDown", "mint", "Abono"],
  gasto: ["arrowUp", "peach", "Gasto"],
  comision_bold: ["card", "peach", "Comisión Bold"],
  cargo_bancario: ["bank", "peach", "Cargo bancario"],
  reintegro: ["undo", "mint", "Reintegro"],
  traslado: ["swap", "sky", "Traslado"],
  devolucion: ["undo", "rose", "Devolución"],
  anulacion: ["x", "rose", "Venta anulada"],
  retiro_utilidad: ["heart", "rose", "Retiro de utilidades"],
  asignacion_bolsillo: ["pocket", "lav", "Asignación a bolsillo"],
  ajuste: ["scale", "butter", "Ajuste"],
  liberacion: ["pocket", "mint", "Pasado a utilidades"],
};

// ---------- Marcas propias de las cuentas ----------
// Cada cuenta tiene su sello dibujado aquí (no son los logos de los bancos):
// un cuadrado con volumen, su tono y una figura que cuenta qué es.
interface Sello { a: string; b: string; glifo: string; ink: string; sigla: string }
const SELLOS: Record<string, Sello> = {
  bancolombia: { a: "#EFD27A", b: "#C9972B", ink: "#2A1F08", sigla: "Bancolombia",
    glifo: '<path d="M13 10.5h8.2a4.3 4.3 0 0 1 0 8.6H13zM13 19.1h9.2a4.7 4.7 0 0 1 0 9.4H13z" fill="none" stroke="currentColor" stroke-width="3" stroke-linejoin="round"/><circle cx="28.6" cy="11.4" r="1.9" fill="currentColor"/>' },
  bold: { a: "#3A3531", b: "#12100F", ink: "#F3E3BF", sigla: "Bold",
    glifo: '<path d="M14 9v22" stroke="currentColor" stroke-width="3.6" stroke-linecap="round"/><circle cx="21.6" cy="23.2" r="6.2" fill="none" stroke="currentColor" stroke-width="3.6"/><circle cx="29.8" cy="11" r="1.9" fill="#E2BB7A"/>' },
  bold_datafono: { a: "#6A7580", b: "#38414A", ink: "#F4F2EE", sigla: "Datáfono",
    glifo: '<rect x="11.5" y="8" width="17" height="24" rx="3.6" fill="none" stroke="currentColor" stroke-width="2.6"/><rect x="14.8" y="11.4" width="10.4" height="5.6" rx="1.4" fill="#E2BB7A"/><path d="M15.2 22h.01M20 22h.01M24.8 22h.01M15.2 26.6h.01M20 26.6h.01M24.8 26.6h.01" stroke="currentColor" stroke-width="2.6" stroke-linecap="round"/>' },
  caja: { a: "#EADBBD", b: "#C9B087", ink: "#4A3510", sigla: "Caja del spa",
    glifo: '<rect x="7.5" y="12" width="25" height="16" rx="3.4" fill="none" stroke="currentColor" stroke-width="2.6"/><circle cx="20" cy="20" r="3.6" fill="none" stroke="currentColor" stroke-width="2.6"/><path d="M11.8 16.2v.01M28.2 23.8v.01" stroke="currentColor" stroke-width="2.8" stroke-linecap="round"/>' },
  caja_mayor: { a: "#A97530", b: "#6B4417", ink: "#FBEBC8", sigla: "Caja mayor",
    glifo: '<rect x="8.5" y="9" width="23" height="22" rx="3.4" fill="none" stroke="currentColor" stroke-width="2.6"/><circle cx="20" cy="20" r="5" fill="none" stroke="currentColor" stroke-width="2.4"/><path d="M20 20l3-3" stroke="#E2BB7A" stroke-width="2.4" stroke-linecap="round"/><path d="M13 31v2.4M27 31v2.4" stroke="currentColor" stroke-width="2.6" stroke-linecap="round"/>' },
  caja_social: { a: "#CBD6D2", b: "#93A7A1", ink: "#1F3D38", sigla: "Caja Social",
    glifo: '<rect x="10.5" y="18" width="19" height="14" rx="3.4" fill="none" stroke="currentColor" stroke-width="2.6"/><path d="M14.6 18v-4.2a5.4 5.4 0 0 1 10.8 0V18" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round"/><circle cx="20" cy="25" r="1.8" fill="currentColor"/>' },
};
let marcaN = 0;
/** Sello de una cuenta. `px` es el lado; sin clave conocida devuelve una billetera neutra. */
export function marca(clave: string, px = 40): HTMLElement {
  const s = SELLOS[clave] ?? { a: "#D8D2C8", b: "#B3AA9C", ink: "#2A2622", sigla: "", glifo: `<g transform="translate(8 8)" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${P.wallet}</g>` };
  const id = `mk${++marcaN}`;
  const el = document.createElement("span");
  el.className = "marca";
  el.style.cssText = `width:${px}px;height:${px}px;border-radius:${Math.round(px * 0.3)}px`;
  el.setAttribute("aria-hidden", "true");
  el.innerHTML = `<svg viewBox="0 0 40 40" width="${px}" height="${px}" style="color:${s.ink}"><defs>
    <linearGradient id="${id}f" x1="0" y1="0" x2="0.8" y2="1"><stop offset="0" stop-color="${s.a}"/><stop offset="1" stop-color="${s.b}"/></linearGradient>
    <linearGradient id="${id}h" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff" stop-opacity=".55"/><stop offset=".5" stop-color="#fff" stop-opacity="0"/></linearGradient></defs>
    <rect width="40" height="40" rx="12" fill="url(#${id}f)"/>
    <rect width="40" height="40" rx="12" fill="url(#${id}h)"/>
    <rect x=".5" y=".5" width="39" height="39" rx="11.5" fill="none" stroke="#000" stroke-opacity=".12"/>${s.glifo}</svg>`;
  return el;
}

export const estiloCuenta: Record<string, [string, string]> = {
  bancolombia: ["bank", "sky"],
  bold: ["wallet", "lav"],
  bold_datafono: ["card", "lav"],
  caja_social: ["lock", "butter"],
  caja_mayor: ["wallet", "mint"],
  caja: ["cash", "mint"],
};

export const estiloBolsillo: Record<string, [string, string]> = {
  diezmo: ["leaf", "mint"],
  reinversion: ["arrowUp", "sky"],
  ahorro_empleada: ["user", "butter"],
  deuda: ["receipt", "peach"],
  util_jessica: ["heart", "rose"],
  util_julieth: ["heart", "lav"],
  sobrante: ["scale", "butter"],
};

/** Íconos de las seis categorías de Jessica. */
export const iconoCategoria: Record<string, string> = {
  Nómina: "nom", Administrativo: "adm", Servicios: "ser", Publicitario: "pub", Arriendo: "arr", Insumos: "ins",
};

/** Tono de cada bolsillo en las barras y puntos de Plata (siempre en la familia cálida). */
export const tonoBolsillo: Record<string, string> = {
  operacion: "#D6D3D1", util_jessica: "#C08A35", util_julieth: "#E2BB7A", diezmo: "#8F8A85",
  reinversion: "#6B6560", ahorro_empleada: "#A8A29E", deuda: "#4A4541", sobrante: "#C9B58A", por_pagar: "#B8836B",
};
