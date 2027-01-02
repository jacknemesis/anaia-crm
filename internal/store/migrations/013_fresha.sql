-- Pagos leídos del informe de Fresha, para compararlos con las ventas.
-- Solo agrega tablas. No toca cuentas, movimientos, bolsillos, saldos ni cierres.
CREATE TABLE fresha_pago (
  id      BIGINT AUTO_INCREMENT PRIMARY KEY,
  fecha   DATE         NOT NULL,
  numero  VARCHAR(40)  NOT NULL DEFAULT '',
  venta   VARCHAR(40)  NOT NULL DEFAULT '',
  clienta VARCHAR(160) NOT NULL DEFAULT '',
  tipo    VARCHAR(80)  NOT NULL DEFAULT '',
  metodo  VARCHAR(80)  NOT NULL,
  clase   VARCHAR(10)  NOT NULL,                 -- pago | reembolso | canje
  cuenta  VARCHAR(20)  NOT NULL DEFAULT '',      -- clave de la cuenta, u otros
  monto   BIGINT       NOT NULL,                 -- con signo
  INDEX ix_fresha_fecha (fecha)
);
CREATE TABLE fresha_informe (                    -- qué días cubre lo que se ha subido
  id         BIGINT AUTO_INCREMENT PRIMARY KEY,
  desde      DATE     NOT NULL,
  hasta      DATE     NOT NULL,
  pagos      INT      NOT NULL,
  subido_por BIGINT   NOT NULL,
  subido_en  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  FOREIGN KEY (subido_por) REFERENCES usuario(id)
);
CREATE TABLE fresha_venta (                      -- ventas que una socia aprobó desde aquí
  movimiento_id BIGINT PRIMARY KEY,
  fecha         DATE   NOT NULL,
  INDEX ix_fresha_venta (fecha),
  FOREIGN KEY (movimiento_id) REFERENCES movimiento(id) ON DELETE CASCADE
);
