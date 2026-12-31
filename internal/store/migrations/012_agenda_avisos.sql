-- Agenda, avisos dentro de la app y notificaciones push.
-- Solo agrega tablas. No toca cuentas, movimientos, bolsillos, saldos ni cierres.
CREATE TABLE cita (
  id           BIGINT AUTO_INCREMENT PRIMARY KEY,
  inicio       DATETIME     NOT NULL,                    -- hora de Bogotá
  minutos      SMALLINT     NOT NULL,
  clienta      VARCHAR(120) NOT NULL,
  servicio     VARCHAR(160) NOT NULL DEFAULT '',
  telefono     VARCHAR(30)  NOT NULL DEFAULT '',
  nota         VARCHAR(500) NOT NULL DEFAULT '',
  estado       VARCHAR(12)  NOT NULL DEFAULT 'agendada', -- agendada | atendida | no_vino | cancelada
  creada_por   BIGINT       NOT NULL,
  creada_en    DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  cambiada_por BIGINT       NULL,
  cambiada_en  DATETIME     NULL,
  INDEX ix_cita_inicio (inicio),
  FOREIGN KEY (creada_por) REFERENCES usuario(id),
  FOREIGN KEY (cambiada_por) REFERENCES usuario(id)
);
CREATE TABLE agenda_google (
  id       TINYINT         PRIMARY KEY,
  enlace   VARBINARY(1200) NOT NULL,                     -- cifrado: quien lo tenga ve el calendario
  leido_en DATETIME        NULL,
  error    VARCHAR(300)    NOT NULL DEFAULT ''
);
CREATE TABLE agenda_evento (                             -- copia de lo que muestra Google
  clave       CHAR(64)     NOT NULL,
  inicio      DATETIME     NOT NULL,
  fin         DATETIME     NOT NULL,
  todo_el_dia BOOLEAN      NOT NULL DEFAULT FALSE,
  titulo      VARCHAR(300) NOT NULL DEFAULT '',
  PRIMARY KEY (clave, inicio),
  INDEX ix_evento_inicio (inicio)
);
CREATE TABLE aviso (
  id          BIGINT AUTO_INCREMENT PRIMARY KEY,
  clave       VARCHAR(120) NOT NULL,                     -- el mismo aviso no sale dos veces
  tipo        VARCHAR(16)  NOT NULL,                     -- banco | grupo | cita | problema
  titulo      VARCHAR(120) NOT NULL,
  texto       VARCHAR(300) NOT NULL DEFAULT '',
  ruta        VARCHAR(80)  NOT NULL DEFAULT '',
  solo_socias BOOLEAN      NOT NULL DEFAULT TRUE,
  autor       BIGINT       NULL,                         -- a quien lo causó no se le avisa
  creado_en   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY ux_aviso (clave),
  FOREIGN KEY (autor) REFERENCES usuario(id)
);
CREATE TABLE aviso_visto (
  aviso_id   BIGINT NOT NULL,
  usuario_id BIGINT NOT NULL,
  PRIMARY KEY (aviso_id, usuario_id),
  FOREIGN KEY (aviso_id) REFERENCES aviso(id) ON DELETE CASCADE,
  FOREIGN KEY (usuario_id) REFERENCES usuario(id)
);
CREATE TABLE push_llave (
  id      TINYINT        PRIMARY KEY,
  publica VARCHAR(120)   NOT NULL,
  privada VARBINARY(400) NOT NULL                        -- cifrada
);
CREATE TABLE push_equipo (
  id         BIGINT AUTO_INCREMENT PRIMARY KEY,
  usuario_id BIGINT       NOT NULL,
  huella     CHAR(64)     NOT NULL,
  endpoint   TEXT         NOT NULL,
  p256dh     VARCHAR(120) NOT NULL,
  auth       VARCHAR(60)  NOT NULL,
  creado_en  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY ux_push (huella),
  FOREIGN KEY (usuario_id) REFERENCES usuario(id)
);
