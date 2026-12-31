-- Mensajes del grupo de contabilidad y correo de la plataforma.
-- Solo agrega tablas. No toca cuentas, movimientos, bolsillos, saldos ni cierres.
CREATE TABLE whatsapp_mensaje (
  id            BIGINT AUTO_INCREMENT PRIMARY KEY,
  grupo         VARCHAR(80)  NOT NULL,
  wa_id         VARCHAR(80)  NOT NULL,
  grupo_nombre  VARCHAR(160) NOT NULL DEFAULT '',
  autor         VARCHAR(120) NOT NULL DEFAULT '',
  enviado_en    DATETIME     NOT NULL,
  tipo          VARCHAR(12)  NOT NULL,             -- foto | documento | texto | audio | video
  texto         TEXT         NULL,
  archivo       VARCHAR(120) NULL,                 -- nombre en la carpeta de comprobantes
  mime          VARCHAR(40)  NOT NULL DEFAULT '',
  estado        VARCHAR(12)  NOT NULL DEFAULT 'pendiente', -- pendiente | contexto | registrando | registrado | descartado | borrado
  lectura       JSON         NULL,                 -- lo que propuso la IA; nunca se registra solo
  intentos      INT          NOT NULL DEFAULT 0,
  movimiento_id BIGINT       NULL,                 -- movimiento que ya existía, si la persona lo señaló
  resuelto_por  BIGINT       NULL,
  resuelto_en   DATETIME     NULL,
  UNIQUE KEY ux_wa (grupo, wa_id),
  INDEX ix_wa_estado (estado, enviado_en),
  FOREIGN KEY (movimiento_id) REFERENCES movimiento(id) ON DELETE SET NULL, -- no estorba al anular
  FOREIGN KEY (resuelto_por) REFERENCES usuario(id)
);
CREATE TABLE whatsapp_cursor (
  id    TINYINT  PRIMARY KEY,
  serie CHAR(36) NOT NULL,
  n     BIGINT   NOT NULL
);
CREATE TABLE correo_config (
  id            TINYINT       PRIMARY KEY,
  clave         VARBINARY(400) NOT NULL,           -- cifrada; la llave no está en la base
  aviso         BOOLEAN       NOT NULL DEFAULT FALSE,
  destinatarios VARCHAR(500)  NOT NULL DEFAULT '',
  ultimo_aviso  DATE          NULL
);
