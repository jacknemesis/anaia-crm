package store

import (
	"testing"

	"github.com/jacknemesis/anaia-crm/internal/extracto"
)

func pp(n int64) *int64 { return &n }

func TestUltimoSaldo(t *testing.T) {
	asc := []extracto.Fila{{Fecha: "2026-11-01", Saldo: pp(10)}, {Fecha: "2026-11-02", Saldo: pp(20)}, {Fecha: "2026-11-02", Saldo: pp(30)}}
	if v, f, ok := ultimoSaldo(asc); !ok || v != 30 || f != "2026-11-02" {
		t.Errorf("ascendente: %d %s %v", v, f, ok)
	}
	desc := []extracto.Fila{{Fecha: "2026-11-02", Saldo: pp(30)}, {Fecha: "2026-11-02", Saldo: pp(20)}, {Fecha: "2026-11-01", Saldo: pp(10)}}
	if v, _, _ := ultimoSaldo(desc); v != 30 {
		t.Errorf("descendente: %d", v)
	}
	if _, _, ok := ultimoSaldo([]extracto.Fila{{Fecha: "2026-11-01"}}); ok {
		t.Error("sin saldo no debe devolver nada")
	}
}
