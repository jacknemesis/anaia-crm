-- Módulo contable (brief, sección 4.3). Montos en pesos enteros (BIGINT).

CREATE TABLE usuario (
  id         BIGINT AUTO_INCREMENT PRIMARY KEY,
  nombre     VARCHAR(80)  NOT NULL UNIQUE,
  rol        VARCHAR(10)  NOT NULL, -- socia | staff | turno
  pin_hash   VARCHAR(100) NOT NULL,
  activo     BOOLEAN      NOT NULL DEFAULT TRUE,
  creado_en  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE sesion (
  token      CHAR(64)  PRIMARY KEY,
  usuario_id BIGINT    NOT NULL,
  expira_en  DATETIME  NOT NULL,
  FOREIGN KEY (usuario_id) REFERENCES usuario(id)
);

CREATE TABLE config (
  clave VARCHAR(60)  PRIMARY KEY,
  valor VARCHAR(255) NOT NULL
);

CREATE TABLE cuenta (
  id            BIGINT AUTO_INCREMENT PRIMARY KEY,
  clave         VARCHAR(20) NOT NULL UNIQUE, -- bancolombia | bold | caja
  nombre        VARCHAR(60) NOT NULL,
  tipo          VARCHAR(10) NOT NULL,        -- banco | caja
  saldo_inicial BIGINT      NOT NULL DEFAULT 0,
  orden         INT         NOT NULL DEFAULT 0
);

CREATE TABLE socio (
  id             BIGINT AUTO_INCREMENT PRIMARY KEY,
  nombre         VARCHAR(80) NOT NULL UNIQUE,
  usuario_id     BIGINT NULL,
  pct_bp         INT    NULL, -- puntos básicos; NULL = TODO confirmar
  sueldo_mensual BIGINT NULL,
  FOREIGN KEY (usuario_id) REFERENCES usuario(id)
);

CREATE TABLE bolsillo (
  id            BIGINT AUTO_INCREMENT PRIMARY KEY,
  clave         VARCHAR(30) NOT NULL UNIQUE,
  nombre        VARCHAR(60) NOT NULL,
  socio_id      BIGINT NULL,
  saldo_inicial BIGINT NOT NULL DEFAULT 0,
  orden         INT    NOT NULL DEFAULT 0,
  FOREIGN KEY (socio_id) REFERENCES socio(id)
);

CREATE TABLE categoria_gasto (
  id              BIGINT AUTO_INCREMENT PRIMARY KEY,
  nombre          VARCHAR(80) NOT NULL UNIQUE,
  es_fijo_mensual BOOLEAN     NOT NULL DEFAULT FALSE,
  regla_mes       VARCHAR(10) NOT NULL DEFAULT 'mismo', -- mismo | anterior
  tope_mensual    BIGINT      NULL,
  tipo_mov        VARCHAR(20) NOT NULL DEFAULT 'gasto', -- gasto | comision_bold | cargo_bancario
  activa          BOOLEAN     NOT NULL DEFAULT TRUE,
  orden           INT         NOT NULL DEFAULT 0
);

CREATE TABLE cierre_mensual (
  id               BIGINT AUTO_INCREMENT PRIMARY KEY,
  mes              CHAR(7) NOT NULL UNIQUE,
  ventas_total     BIGINT  NOT NULL,
  gastos_total     BIGINT  NOT NULL,
  utilidad         BIGINT  NOT NULL,
  diezmo           BIGINT  NOT NULL,
  reinversion      BIGINT  NOT NULL,
  ahorro_empleada  BIGINT  NOT NULL,
  abono_deuda      BIGINT  NOT NULL,
  detalle_json     JSON    NOT NULL,
  nota             VARCHAR(500) NOT NULL DEFAULT '',
  cerrado_por      BIGINT  NOT NULL,
  cerrado_en       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (cerrado_por) REFERENCES usuario(id)
);

CREATE TABLE movimiento (
  id                        BIGINT AUTO_INCREMENT PRIMARY KEY,
  tipo                      VARCHAR(20) NOT NULL,
  cuenta_id                 BIGINT NULL,
  bolsillo_id               BIGINT NULL,
  categoria_id              BIGINT NULL,
  monto                     BIGINT NOT NULL,
  signo                     TINYINT NOT NULL,
  fecha_pago                DATE    NOT NULL,
  mes_contable              CHAR(7) NOT NULL,
  descripcion               VARCHAR(300) NOT NULL DEFAULT '',
  comprobante               VARCHAR(120) NULL,
  registrado_por            BIGINT NOT NULL,
  movimiento_relacionado_id BIGINT NULL,
  cierre_id                 BIGINT NULL,
  estado                    VARCHAR(12) NOT NULL DEFAULT 'pendiente', -- pendiente | validado | conciliado
  creado_en                 TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT monto_positivo CHECK (monto > 0),
  CONSTRAINT signo_valido CHECK (signo IN (-1, 1)),
  FOREIGN KEY (cuenta_id) REFERENCES cuenta(id),
  FOREIGN KEY (bolsillo_id) REFERENCES bolsillo(id),
  FOREIGN KEY (categoria_id) REFERENCES categoria_gasto(id),
  FOREIGN KEY (registrado_por) REFERENCES usuario(id),
  FOREIGN KEY (movimiento_relacionado_id) REFERENCES movimiento(id),
  FOREIGN KEY (cierre_id) REFERENCES cierre_mensual(id),
  INDEX idx_mov_mes (mes_contable),
  INDEX idx_mov_fecha (fecha_pago)
);

-- Saldo real observado (arqueo de caja, extracto, saldo leído en la app del banco).
CREATE TABLE saldo_real (
  id             BIGINT AUTO_INCREMENT PRIMARY KEY,
  cuenta_id      BIGINT NOT NULL,
  fecha          DATE   NOT NULL,
  monto          BIGINT NOT NULL,
  origen         VARCHAR(12) NOT NULL, -- arqueo | extracto | manual
  registrado_por BIGINT NOT NULL,
  creado_en      TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (cuenta_id) REFERENCES cuenta(id),
  FOREIGN KEY (registrado_por) REFERENCES usuario(id)
);

CREATE TABLE arqueo_caja (
  id              BIGINT AUTO_INCREMENT PRIMARY KEY,
  fecha           DATE   NOT NULL,
  usuario_id      BIGINT NOT NULL,
  saldo_inicial   BIGINT NOT NULL,
  ventas_efectivo BIGINT NOT NULL,
  vales           BIGINT NOT NULL,
  esperado        BIGINT NOT NULL,
  contado         BIGINT NOT NULL,
  diferencia      BIGINT NOT NULL,
  nota            VARCHAR(300) NOT NULL DEFAULT '',
  creado_en       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (usuario_id) REFERENCES usuario(id)
);

-- Conciliación (siguiente iteración): tablas listas para cargar extractos.
CREATE TABLE extracto_linea (
  id            BIGINT AUTO_INCREMENT PRIMARY KEY,
  cuenta_id     BIGINT NOT NULL,
  fecha         DATE   NOT NULL,
  descripcion   VARCHAR(300) NOT NULL,
  monto         BIGINT NOT NULL,
  movimiento_id BIGINT NULL,
  estado_match  VARCHAR(12) NOT NULL DEFAULT 'por_revisar',
  FOREIGN KEY (cuenta_id) REFERENCES cuenta(id),
  FOREIGN KEY (movimiento_id) REFERENCES movimiento(id)
);

CREATE TABLE regla_auto (
  id           BIGINT AUTO_INCREMENT PRIMARY KEY,
  patron_texto VARCHAR(80) NOT NULL,
  cuenta_id    BIGINT NULL,
  categoria_id BIGINT NULL,
  FOREIGN KEY (cuenta_id) REFERENCES cuenta(id),
  FOREIGN KEY (categoria_id) REFERENCES categoria_gasto(id)
);
