// Convierte lo que llega de WhatsApp en filas de la cola. Lo que no sea de un
// grupo elegido se descarta aquí mismo y nunca toca el disco.
import { extractMessageContent, getContentType, proto } from 'baileys'

const TIPOS = { imageMessage: 'foto', documentMessage: 'documento', audioMessage: 'audio', videoMessage: 'video', conversation: 'texto', extendedTextMessage: 'texto' }
const BAJAR = /^(image\/(jpeg|png|webp|heic)|application\/pdf)$/
const MAX = 12 * 1024 * 1024
const limpio = m => (m || '').split(';')[0].trim().toLowerCase()

const textoDe = c => c?.conversation || c?.extendedTextMessage?.text || c?.imageMessage?.caption || c?.videoMessage?.caption || c?.documentMessage?.caption || null

export class Lector {
  constructor(almacen, bajar, espera = 3000) {
    this.a = almacen
    this.bajar = bajar // (WAMessage) => Promise<Buffer>
    this.espera = espera
    this.yo = 'Celular conectado' // el nombre del perfil llega al conectar
    this.bajando = Promise.resolve()
  }

  recibir(mensajes = []) {
    for (const m of mensajes) {
      const grupo = m.key?.remoteJid
      if (!grupo?.endsWith('@g.us') || !m.key.id || !m.message) continue
      const desde = this.a.desde(grupo)
      const ts = Number(m.messageTimestamp ?? 0) || Math.floor(Date.now() / 1000)
      if (desde == null || ts < desde) continue
      const c = extractMessageContent(m.message)
      const aviso = c?.protocolMessage
      if (aviso) {
        if (aviso.type === proto.Message.ProtocolMessage.Type.REVOKE) this.borrar(aviso.key?.id, grupo, ts)
        else if (aviso.editedMessage) this.editar(aviso.key?.id, grupo, aviso.editedMessage, ts)
        continue
      }
      const clave = getContentType(c)
      const tipo = TIPOS[clave]
      if (!tipo) continue
      const mime = limpio(c[clave].mimetype)
      const sirve = (tipo === 'foto' || tipo === 'documento') && BAJAR.test(mime) && Number(c[clave].fileLength ?? 0) <= MAX
      this.a.encolar({
        accion: 'nuevo', id: m.key.id, grupo, ts, tipo, texto: textoDe(c), mime: sirve ? mime : null,
        autor: m.key.fromMe ? this.yo : m.pushName || 'Sin nombre',
        crudo: sirve ? proto.WebMessageInfo.encode({ key: m.key, message: m.message, messageTimestamp: m.messageTimestamp }).finish() : null,
      })
    }
    return this.bajarPendientes()
  }

  borrar(id, grupo, ts = Math.floor(Date.now() / 1000)) {
    if (id && this.a.desde(grupo) != null) this.a.encolar({ accion: 'borrado', id, grupo, ts })
  }

  editar(id, grupo, mensaje, ts = Math.floor(Date.now() / 1000)) {
    const texto = textoDe(extractMessageContent(mensaje))
    if (id && texto && this.a.desde(grupo) != null) this.a.encolar({ accion: 'editado', id, grupo, ts, texto })
  }

  bajarPendientes() {
    return (this.bajando = this.bajando.then(async () => {
      for (const f of this.a.sinBajar()) {
        let archivo = null
        for (let i = 0; i < 3 && !archivo; i++) {
          if (i) await new Promise(r => setTimeout(r, this.espera * i))
          try {
            const b = await this.bajar(proto.WebMessageInfo.decode(f.crudo))
            if (b.length && b.length <= MAX) archivo = b
          } catch { /* se reintenta; si no se puede, el CRM avisa que falta la foto */ }
        }
        this.a.terminar(f.n, archivo)
      }
    }).catch(e => console.error('archivos:', e.message)))
  }
}
