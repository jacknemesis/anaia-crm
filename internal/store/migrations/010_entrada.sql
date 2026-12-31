-- Entrada: los fallos viejos caducan y hay enlaces de un solo uso para poner PIN.
-- Solo toca el control de acceso. No toca cuentas, movimientos, saldos ni cierres.
ALTER TABLE acceso_usuario ADD COLUMN ultimo_fallo DATETIME NULL;
CREATE TABLE acceso_enlace (
  huella     CHAR(64) PRIMARY KEY, -- sha256 del código; el código no se guarda
  usuario_id BIGINT   NOT NULL,
  expira_en  DATETIME NOT NULL,
  FOREIGN KEY (usuario_id) REFERENCES usuario(id)
);
