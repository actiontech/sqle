package driver

import (
	"context"
	"strings"
	"testing"

	driverV2 "github.com/actiontech/sqle/sqle/driver/v2"
	hclog "github.com/hashicorp/go-hclog"
)

func newParseOnlyDriver() *DriverImpl {
	return &DriverImpl{
		Log:    hclog.NewNullLogger(),
		Config: &driverV2.Config{},
	}
}

func TestDriverImpl_Parse_Boundaries(t *testing.T) {
	p := newParseOnlyDriver()
	ctx := context.Background()

	tests := []struct {
		name        string
		sql         string
		wantCount   int
		wantErr     bool
		wantTypes   []string // optional; empty skips type assert
		contains    []string // each node Text should contain corresponding substring (by index if shorter, skip)
		allContain  string   // every node Text contains
		noneEmpty   bool
	}{
		{
			name:      "multi_statements",
			sql:       "SELECT 1; INSERT INTO t VALUES (1); UPDATE t SET a=2 WHERE id=1;",
			wantCount: 3,
			wantTypes: []string{driverV2.SQLTypeDQL, driverV2.SQLTypeDML, driverV2.SQLTypeDML},
			noneEmpty: true,
		},
		{
			name:      "line_and_block_comments",
			// 行/块注释保留在后续语句 Text 前缀中；classifySQL 按 Text 前缀判定，故只断言切分数与内容
			sql:       "SELECT 1; -- comment\n/* block */ SELECT 2;",
			wantCount: 2,
			contains:  []string{"SELECT 1", "SELECT 2"},
			noneEmpty: true,
		},
		{
			name:      "semicolon_inside_single_quotes",
			sql:       "INSERT INTO t(c) VALUES ('a;b'); SELECT 1;",
			wantCount: 2,
			wantTypes: []string{driverV2.SQLTypeDML, driverV2.SQLTypeDQL},
			noneEmpty: true,
		},
		{
			name:      "semicolon_inside_double_quotes_identifier_style",
			sql:       `SELECT "col;name" FROM t; SELECT 2;`,
			wantCount: 2,
			wantTypes: []string{driverV2.SQLTypeDQL, driverV2.SQLTypeDQL},
			noneEmpty: true,
		},
		{
			name: "delimiter_and_stored_procedure",
			sql: `DELIMITER //
CREATE PROCEDURE p1()
BEGIN
  SELECT 1;
END //
DELIMITER ;
CALL p1();`,
			wantCount: 2, // CREATE PROCEDURE ... END; CALL p1();
			noneEmpty: true,
		},
		{
			name:      "trailing_empty_and_whitespace_only_skipped",
			sql:       "SELECT 1;;;   ;\n",
			wantCount: 1,
			wantTypes: []string{driverV2.SQLTypeDQL},
			noneEmpty: true,
		},
		{
			name:      "empty_input",
			sql:       "",
			wantCount: 0,
		},
		{
			name:      "whitespace_only",
			sql:       "   \n\t  ",
			wantCount: 0,
		},
		{
			name:      "ddl_create_table",
			sql:       "CREATE TABLE t(id INT PRIMARY KEY); DROP TABLE t;",
			wantCount: 2,
			wantTypes: []string{driverV2.SQLTypeDDL, driverV2.SQLTypeDDL},
			noneEmpty: true,
		},
		{
			name: "non_mysql_pg_inherits_boundary",
			// PG-style CREATE ... INHERITS is Unparsed for MySQL parser but must still split on ';'
			sql: `create table child(like parent including all) inherits(parent);
SELECT 1;`,
			wantCount: 2,
			noneEmpty: true,
		},
		{
			name:      "non_mysql_grant_and_select_mixed",
			sql:       "grant select on t to u; SELECT 1 FROM dual;",
			wantCount: 2,
			noneEmpty: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nodes, err := p.Parse(ctx, tt.sql)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (nodes=%d)", len(nodes))
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}
			if len(nodes) != tt.wantCount {
				var texts []string
				for _, n := range nodes {
					texts = append(texts, n.Text)
				}
				t.Fatalf("want %d nodes, got %d: %v", tt.wantCount, len(nodes), texts)
			}
			if tt.noneEmpty {
				for i, n := range nodes {
					if strings.TrimSpace(n.Text) == "" {
						t.Fatalf("node[%d] Text is empty", i)
					}
					if n.Fingerprint == "" && tt.wantCount > 0 {
						// fingerprint may be empty only if PerfectParse failed — treat as failure for success cases
						t.Fatalf("node[%d] Fingerprint is empty; text=%q", i, n.Text)
					}
				}
			}
			for i, wantType := range tt.wantTypes {
				if i >= len(nodes) {
					break
				}
				if nodes[i].Type != wantType {
					t.Errorf("node[%d] Type=%q want %q text=%q", i, nodes[i].Type, wantType, nodes[i].Text)
				}
			}
			for i, sub := range tt.contains {
				if i >= len(nodes) {
					break
				}
				if !strings.Contains(nodes[i].Text, sub) {
					t.Errorf("node[%d] Text %q missing %q", i, nodes[i].Text, sub)
				}
			}
			if tt.allContain != "" {
				for i, n := range nodes {
					if !strings.Contains(n.Text, tt.allContain) {
						t.Errorf("node[%d] Text %q missing %q", i, n.Text, tt.allContain)
					}
				}
			}
		})
	}
}
