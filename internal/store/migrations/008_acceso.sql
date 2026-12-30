-- Control de acceso: intentos fallidos y PIN con las reglas nuevas.
-- Solo agrega una tabla. No toca usuarios, cuentas, movimientos ni cierres.
CREATE TABLE acceso_usuario (
  usuario_id      BIGINT   PRIMARY KEY,
  fallos          INT      NOT NULL DEFAULT 0,
  bloqueado_hasta DATETIME NULL,
  pin_seguro      BOOLEAN  NOT NULL DEFAULT FALSE, -- PIN puesto con el mínimo de 6 números
  FOREIGN KEY (usuario_id) REFERENCES usuario(id)
);
