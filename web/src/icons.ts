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
  bell: '<path d="M6 16.5V11a6 6 0 0 1 12 0v5.5l1.5 1.8h-15z"/><path d="M10 20.8a2.2 2.2 0 0 0 4 0"/>',
  google: '<rect x="4" y="5.5" width="16" height="14.5" rx="2.2"/><path d="M4 10h16M8.5 3.5v4M15.5 3.5v4"/><path d="m9 15 2.2 2.2L15.5 13"/>',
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
