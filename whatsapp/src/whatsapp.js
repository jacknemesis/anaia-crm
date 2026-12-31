// Sesión de WhatsApp como dispositivo vinculado. Solo escucha: aquí no existe
// ninguna función que envíe mensajes ni que marque chats como leídos.
import fs from 'node:fs'
import makeWASocket, { Browsers, DisconnectReason, downloadMediaMessage, fetchLatestWaWebVersion, useSqliteAuthState } from 'baileys'
import pino from 'pino'

const log = pino({ level: process.env.WA_LOG || 'silent' })

export class WhatsApp {
  estado = 'apagado' // apagado | conectando | esperando_qr | conectado | detenido
  qr = null
  numero = null
  error = null
  #intentos = 0
  #reloj = null
  #sock = null
  #auth = null
  #version

  constructor(almacen, sesion) {
    this.a = almacen
    this.sesion = sesion
    this.lector = null
  }

  vinculado() {
    return fs.existsSync(this.sesion)
  }

  bajar = m => downloadMediaMessage(m, 'buffer', {}, { logger: log, reuploadRequest: this.#sock?.updateMediaMessage })

  async conectar() {
    if (['conectando', 'esperando_qr', 'conectado'].includes(this.estado)) return
    clearTimeout(this.#reloj)
    this.estado = 'conectando'
    this.error = null
    try {
      this.#auth = await useSqliteAuthState({ dbPath: this.sesion, driver: 'node:sqlite' })
      fs.chmodSync(this.sesion, 0o600)
      const sock = makeWASocket({
        auth: this.#auth.state,
        logger: log,
        browser: Browsers.ubuntu('Anaia CRM'),
        ...(this.#version ? { version: this.#version } : {}),
        markOnlineOnConnect: false, // el celular sigue sonando
        syncFullHistory: false,
        shouldSyncHistoryMessage: () => false,
        getMessage: async () => undefined,
      })
      this.#sock = sock
      this.#escuchar(sock)
    } catch (e) {
      this.error = 'No se pudo iniciar la conexión. Se reintenta sola.'
      console.error('conectar:', e.message)
      this.#auth?.close()
      this.#reintentar()
    }
  }

  #reintentar() {
    this.estado = 'apagado'
    this.#reloj = setTimeout(() => this.conectar(), Math.min(60_000, 2000 * 2 ** this.#intentos++))
  }

  #escuchar(sock) {
    const en = (ev, fn) => sock.ev.on(ev, d => { try { fn(d) } catch (e) { console.error(ev, e.message) } })
    sock.ev.on('creds.update', () => this.#auth.saveCreds())
    en('connection.update', u => this.#conexion(u, sock))
    en('groups.upsert', l => l.forEach(g => this.a.nombrar(g.id, g.subject)))
    en('groups.update', l => l.forEach(g => this.a.nombrar(g.id, g.subject)))
    en('messages.upsert', ({ messages }) => this.lector.recibir(messages))
    en('messages.update', l => l.forEach(({ key, update }) => {
      if (update.message === null) this.lector.borrar(key.id, key.remoteJid)
      else if (update.message?.editedMessage) this.lector.editar(key.id, key.remoteJid, update.message.editedMessage.message)
    }))
    // Si WhatsApp cree que este equipo está en línea, el celular deja de sonar.
    const ausente = () => this.estado === 'conectado' && sock === this.#sock && sock.sendPresenceUpdate('unavailable').catch(() => {})
    const reloj = setInterval(ausente, 5 * 60_000)
    sock.ev.on('connection.update', u => {
      if (u.connection === 'close') clearInterval(reloj)
      else if (u.connection === 'open') setTimeout(ausente, 1500)
    })
    sock.ev.on('creds.update', u => u.me && setTimeout(ausente, 1500))
  }

  #conexion({ connection, lastDisconnect, qr }, sock) {
    if (sock !== this.#sock) return
    if (qr) {
      this.qr = qr
      this.estado = 'esperando_qr'
    }
    if (connection === 'open') {
      this.estado = 'conectado'
      this.qr = this.error = null
      this.#intentos = 0
      this.numero = (sock.user?.phoneNumber || sock.user?.id || '').split(/[:@]/)[0] || null
      if (sock.user?.name) this.lector.yo = sock.user.name
      this.actualizarGrupos()
      this.lector.bajarPendientes()
    }
    if (connection !== 'close') return
    const codigo = lastDisconnect?.error?.output?.statusCode
    const vinculado = !!this.#auth.state.creds.me?.id
    this.qr = this.#sock = null
    this.#auth.close()
    this.estado = 'apagado'
    if (codigo === DisconnectReason.loggedOut) {
      this.#olvidar()
      this.error = 'La sesión se cerró desde el celular. Vuelve a escanear el código.'
    } else if (codigo === DisconnectReason.connectionReplaced || codigo === DisconnectReason.forbidden) {
      this.estado = 'detenido' // insistir aquí pone en riesgo la cuenta
      this.error = codigo === DisconnectReason.forbidden
        ? 'WhatsApp rechazó la cuenta. Revisa el celular antes de volver a conectar.'
        : 'Otra conexión tomó esta sesión. Vuelve a conectar cuando quieras.'
    } else if (codigo === DisconnectReason.restartRequired) {
      this.conectar() // paso normal justo después de escanear
    } else if (codigo === 405) {
      fetchLatestWaWebVersion({}).then(v => (this.#version = v.version)).catch(() => {}).finally(() => this.#reintentar())
    } else if (vinculado) {
      this.#reintentar()
    } else {
      this.#olvidar()
      this.error = 'El código venció. Pide uno nuevo.'
    }
  }

  async actualizarGrupos() {
    if (this.estado !== 'conectado') return
    try {
      for (const g of Object.values(await this.#sock.groupFetchAllParticipating())) this.a.nombrar(g.id, g.subject)
    } catch (e) { console.error('grupos:', e.message) }
  }

  #olvidar() {
    for (const s of ['', '-wal', '-shm']) fs.rmSync(this.sesion + s, { force: true })
    this.numero = null
  }

  async desvincular() {
    clearTimeout(this.#reloj)
    const s = this.#sock
    this.#sock = null
    if (s) {
      await Promise.race([s.logout().catch(() => {}), new Promise(r => setTimeout(r, 8000))])
      s.end(undefined)
      this.#auth?.close()
    }
    this.#olvidar()
    this.a.vaciar()
    this.estado = 'apagado'
    this.qr = this.error = null
  }

  cerrar() {
    clearTimeout(this.#reloj)
    const s = this.#sock
    this.#sock = null
    s?.end(undefined)
  }
}
