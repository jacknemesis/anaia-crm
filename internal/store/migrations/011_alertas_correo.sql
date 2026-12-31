-- Lectura de las alertas del banco en el correo del spa.
-- Solo agrega tablas. No toca cuentas, movimientos, bolsillos, saldos ni cierres.
CREATE TABLE alerta_buzon (
  id               TINYINT        PRIMARY KEY,
  correo           VARCHAR(190)   NOT NULL,
  clave            VARBINARY(400) NOT NULL,             -- cifrada; la llave no está en la base
  desde            DATE           NOT NULL,
  term_bancolombia CHAR(4)        NOT NULL DEFAULT '',  -- últimos 4: una alerta de otra cuenta no se carga
  term_bold        CHAR(4)        NOT NULL DEFAULT '',
  carpeta          VARCHAR(190)   NOT NULL DEFAULT '',
  uid_validez      BIGINT         NOT NULL DEFAULT 0,
  ultimo_uid       BIGINT         NOT NULL DEFAULT 0,
  leido_en         DATETIME       NULL,
  error            VARCHAR(300)   NOT NULL DEFAULT ''
);
CREATE TABLE alerta_correo (
  id           BIGINT AUTO_INCREMENT PRIMARY KEY,
  mensaje_id   CHAR(64)     NOT NULL,                   -- huella del Message-ID: no se lee dos veces
  remitente    VARCHAR(190) NOT NULL,
  asunto       VARCHAR(300) NOT NULL DEFAULT '',
  texto        TEXT         NULL,                       -- solo mientras alguien tenga que mirarlo
  recibido     DATETIME     NOT NULL,
  estado       VARCHAR(16)  NOT NULL,                   -- cargada | por_ver | sin_movimiento | descartada
  motivo       VARCHAR(200) NOT NULL DEFAULT '',
  lectura      JSON         NULL,                       -- propuesta; nunca se carga sola
  linea_id     BIGINT       NULL,
  resuelto_por BIGINT       NULL,
  resuelto_en  DATETIME     NULL,
  UNIQUE KEY ux_alerta_mensaje (mensaje_id),
  INDEX ix_alerta_estado (estado, recibido),
  FOREIGN KEY (linea_id) REFERENCES extracto_linea(id) ON DELETE SET NULL,
  FOREIGN KEY (resuelto_por) REFERENCES usuario(id)
);
