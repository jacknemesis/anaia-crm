// Cola en disco entre WhatsApp y el CRM. Solo guarda mensajes de los grupos que
// las socias eligieron, y los borra cuando el CRM confirma que ya los tiene.
import { randomUUID } from 'node:crypto'
import { DatabaseSync } from 'node:sqlite'

const ESQUEMA = `
PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA secure_delete=ON;
CREATE TABLE IF NOT EXISTS datos(clave TEXT PRIMARY KEY, valor TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS grupos(jid TEXT PRIMARY KEY, nombre TEXT NOT NULL, desde INTEGER);
CREATE TABLE IF NOT EXISTS cola(
  n INTEGER PRIMARY KEY AUTOINCREMENT, accion TEXT NOT NULL, id TEXT NOT NULL, grupo TEXT NOT NULL,
  autor TEXT, ts INTEGER NOT NULL, tipo TEXT, texto TEXT, mime TEXT, crudo BLOB, archivo BLOB,
  listo INTEGER NOT NULL DEFAULT 1);
`

export class Almacen {
  constructor(ruta) {
    this.db = new DatabaseSync(ruta)
    this.db.exec(ESQUEMA)
    this.db.prepare("INSERT OR IGNORE INTO datos VALUES('serie',?)").run(randomUUID())
    // Identifica esta cola: si el volumen se pierde, el CRM sabe que la cuenta empieza de cero.
    this.serie = this.db.prepare("SELECT valor FROM datos WHERE clave='serie'").get().valor
  }

  grupos() {
    return this.db.prepare('SELECT jid, nombre, desde IS NOT NULL activo FROM grupos ORDER BY nombre COLLATE NOCASE').all()
      .map(g => ({ ...g, activo: !!g.activo }))
  }

  nombrar(jid, nombre) {
    if (jid && nombre) this.db.prepare('INSERT INTO grupos(jid,nombre) VALUES(?,?) ON CONFLICT(jid) DO UPDATE SET nombre=excluded.nombre').run(jid, nombre)
  }

  /** Deja activos solo estos grupos. Uno recién elegido se lee desde ahora, sin historial. */
  elegir(jids, ahora = Math.floor(Date.now() / 1000)) {
    const lista = new Set(jids)
    for (const g of this.db.prepare('SELECT jid, desde FROM grupos').all()) {
      const si = lista.has(g.jid)
      if (si !== (g.desde != null)) this.db.prepare('UPDATE grupos SET desde=? WHERE jid=?').run(si ? ahora : null, g.jid)
    }
  }

  desde(jid) {
    return this.db.prepare('SELECT desde FROM grupos WHERE jid=?').get(jid)?.desde ?? null
  }

  encolar(m) {
    return this.db.prepare(`INSERT INTO cola(accion,id,grupo,autor,ts,tipo,texto,mime,crudo,listo) VALUES(?,?,?,?,?,?,?,?,?,?) RETURNING n`)
      .get(m.accion, m.id, m.grupo, m.autor ?? null, m.ts, m.tipo ?? null, m.texto ?? null, m.mime ?? null, m.crudo ?? null, m.crudo ? 0 : 1).n
  }

  sinBajar() {
    return this.db.prepare('SELECT n, crudo FROM cola WHERE listo=0 ORDER BY n').all()
  }

  terminar(n, archivo) {
    this.db.prepare('UPDATE cola SET listo=1, crudo=NULL, archivo=? WHERE n=?').run(archivo ?? null, n)
  }

  /** Lo que sigue después de n, en orden. Pedirlo confirma que lo anterior ya está en el CRM. */
  siguientes(n, limite = 50) {
    this.db.prepare('DELETE FROM cola WHERE n<=? AND listo=1').run(n)
    const filas = this.db.prepare(`SELECT n, accion, id, grupo, autor, ts, tipo, texto, mime, listo, archivo IS NOT NULL con_archivo,
      (SELECT nombre FROM grupos WHERE jid=grupo) grupo_nombre FROM cola WHERE n>? ORDER BY n LIMIT ?`).all(n, limite)
    const falta = filas.findIndex(f => !f.listo) // no adelantarse a una foto que todavía se está bajando
    return (falta < 0 ? filas : filas.slice(0, falta)).map(({ listo, ...f }) => ({ ...f, con_archivo: !!f.con_archivo }))
  }

  archivo(n) {
    return this.db.prepare('SELECT archivo, mime FROM cola WHERE n=? AND archivo IS NOT NULL').get(n)
  }

  /** Al desvincular no queda nada: ni grupos ni mensajes sin entregar. */
  vaciar() {
    this.db.exec('DELETE FROM cola; DELETE FROM grupos;')
  }
}
