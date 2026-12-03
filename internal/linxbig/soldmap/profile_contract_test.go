package soldmap_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/linxbig/soldcore"
	"github.com/crmf/crmf/internal/linxbig/soldmap"
)

func TestVersionedCandidateSourceDeclarationAndFixedSQLStayBoundToMapper(t *testing.T) {
	const root = "../../../connectors/linxbig/sold-subset/v1/"
	// YAML1.2 JSON subset: no extra parser/dependency/coercion in this repo test.
	b, e := os.ReadFile(root + "profile.yaml")
	if e != nil {
		t.Fatal(e)
	}
	var p struct {
		Version       string
		Status        string
		MapperVersion string `json:"mapper_version"`
		Hash          string `json:"declaration_sha256"`
		Source        soldcore.SourceMetadata
		PageLimit     int  `json:"page_limit"`
		Runtime       bool `json:"runtime_enabled"`
		Parquet       bool `json:"parquet_wire_approved"`
		Coverage      bool `json:"coverage_or_deletion_authority"`
		FullMapper    bool `json:"full_mapper_approved"`
		Parameters    struct{ First, Next []string }
	}
	if json.Unmarshal(b, &p) != nil || p.Version != "linxbig-sold-subset/v1" || p.MapperVersion != soldmap.Version || p.Status != "candidate_subset_only_not_runtime_approval" || p.PageLimit != 200 || p.Runtime || p.Parquet || p.Coverage || p.FullMapper {
		t.Fatal("profile capabilities/version changed without review")
	}
	m, e := soldmap.New(101, "America/Sao_Paulo", p.Source)
	if e != nil {
		t.Fatal("profile declaration no longer accepted by actual mapper", e)
	}
	n, v := source()
	got, e := m.MapValues(n, v)
	if e != nil || got.SourceShapeSHA256 != p.Hash {
		t.Fatal("profile/mapper fingerprint drift", e)
	}
	base := "SELECT filial_id, movment_id, numlanc, data_hora, quanti_uni, preco_cad, valor_tot, oper, E_S, apagado, cancelado, produto_id FROM gerente.movment FORCE INDEX (filial_id) WHERE filial_id = ? AND data_hora >= ? AND data_hora < ?"
	for _, tt := range []struct {
		file, want string
		params     []string
		count      int
	}{
		{"first.sql", base + " ORDER BY data_hora, movment_id LIMIT 200;", p.Parameters.First, 3},
		{"next.sql", base + " AND (data_hora > ? OR (data_hora = ? AND movment_id > ?)) ORDER BY data_hora, movment_id LIMIT 200;", p.Parameters.Next, 6},
	} {
		q, e := os.ReadFile(root + tt.file)
		if e != nil {
			t.Fatal(e)
		}
		if strings.Join(strings.Fields(string(q)), " ") != tt.want || strings.Count(string(q), "?") != tt.count || len(tt.params) != tt.count {
			t.Fatal("fixed query projection/scope/order/bindings drift", tt.file)
		}
	}
	if strings.Join(p.Parameters.First, "|") != "trusted_expected_source_filial|from_local_inclusive|until_local_exclusive" || strings.Join(p.Parameters.Next, "|") != "trusted_expected_source_filial|from_local_inclusive|until_local_exclusive|last_local_datetime|last_local_datetime|last_signed_movement_id" {
		t.Fatal("parameter order drift")
	}
}
