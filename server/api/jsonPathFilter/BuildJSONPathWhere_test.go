package jsonPathFilter

import (
	"reflect"
	"testing"
)

func TestBuildJSONPathWhere(t *testing.T) {
	tests := []struct {
		name            string
		jsonPathFilters []string
		column          string
		want            string
		wantVars        []any
		wantErr         bool
	}{
		{
			name:            "Valid Filters",
			jsonPathFilters: []string{"grains.id:pcmtest09.example.com::string", "grains.os:RedHat::string", "grains.gtad:true::bool"},
			column:          "data",
			want:            "data @> ?::jsonb AND data @> ?::jsonb AND data @> ?::jsonb",
			wantVars:        []any{`{"grains":{"id":"pcmtest09.example.com"}}`, `{"grains":{"os":"RedHat"}}`, `{"grains":{"gtad":true}}`},
			wantErr:         false,
		},
		{
			name:            "Period in key",
			jsonPathFilters: []string{"\"grains\".\"id.test\":pcmtest09.example.com::string", "grains.os:RedHat::string", "grains.gtad:true::bool"},
			column:          "data",
			want:            "data @> ?::jsonb AND data @> ?::jsonb AND data @> ?::jsonb",
			wantVars:        []any{`{"grains":{"id.test":"pcmtest09.example.com"}}`, `{"grains":{"os":"RedHat"}}`, `{"grains":{"gtad":true}}`},
			wantErr:         false,
		},
		{
			name:            "Short Filters",
			jsonPathFilters: []string{"id:pcmtest09.example.com::string", "os:RedHat::string", "gtad:true::bool"},
			column:          "data",
			want:            "data @> ?::jsonb AND data @> ?::jsonb AND data @> ?::jsonb",
			wantVars:        []any{`{"id":"pcmtest09.example.com"}`, `{"os":"RedHat"}`, `{"gtad":true}`},
			wantErr:         false,
		},
		{
			name:            "Invalid Filter Format",
			jsonPathFilters: []string{"grains.id:pcmtest09.example.com:string"},
			column:          "data",
			want:            "",
			wantErr:         true,
		},
		{
			name:            "Invalid Key Length",
			jsonPathFilters: []string{"::string"},
			column:          "data",
			want:            "",
			wantErr:         true,
		},
		{
			name:            "Nested JSON Objects",
			jsonPathFilters: []string{"grains.dns.nameservers:143.215.77.4::string"},
			column:          "data",
			want:            "data @> ?::jsonb",
			wantVars:        []any{`{"grains":{"dns":{"nameservers":"143.215.77.4"}}}`},
			wantErr:         false,
		},
		{
			name:            "Multiple Nested JSON Objects",
			jsonPathFilters: []string{"grains.dns.search:gatech.edu::string", "grains.dns.sortlist:[]::array"},
			column:          "data",
			want:            "data @> ?::jsonb AND data @> ?::jsonb",
			wantVars:        []any{`{"grains":{"dns":{"search":"gatech.edu"}}}`, `{"grains":{"dns":{"sortlist":[]}}}`},
			wantErr:         false,
		},
		{
			name:            "Boolean Values",
			jsonPathFilters: []string{"grains.efi:false::bool"},
			column:          "data",
			want:            "data @> ?::jsonb",
			wantVars:        []any{`{"grains":{"efi":false}}`},
			wantErr:         false,
		},
		{
			name:            "Null Values",
			jsonPathFilters: []string{"grains.apparmor.profiles.1password:null::null"},
			column:          "data",
			want:            "data @> ?::jsonb",
			wantVars:        []any{`{"grains":{"apparmor":{"profiles":{"1password":null}}}}`},
			wantErr:         false,
		},
		{
			name:            "Integer Values",
			jsonPathFilters: []string{"grains.gid:0::int"},
			column:          "data",
			want:            "data @> ?::jsonb",
			wantVars:        []any{`{"grains":{"gid":0}}`},
			wantErr:         false,
		},
		{
			name:            "Float Values",
			jsonPathFilters: []string{"grains.memory.size:16.1::float"},
			column:          "data",
			want:            "data @> ?::jsonb",
			wantVars:        []any{`{"grains":{"memory":{"size":16.1}}}`},
			wantErr:         false,
		},
		{
			name:            "Array Values",
			jsonPathFilters: []string{"grains.dns.ip4_nameservers:[143.215.77.4,130.207.244.251,130.207.244.244]::array"},
			column:          "data",
			want:            "data @> ?::jsonb",
			wantVars:        []any{`{"grains":{"dns":{"ip4_nameservers":["143.215.77.4","130.207.244.251","130.207.244.244"]}}}`},
			wantErr:         false,
		},
		{
			name:            "Not Equals Filter",
			jsonPathFilters: []string{"grains.acc.installed:true::bool::not"},
			column:          "data",
			want:            "NOT (data @> ?::jsonb)",
			wantVars:        []any{`{"grains":{"acc":{"installed":true}}}`},
			wantErr:         false,
		},
		{
			name:            "Quotes stay in the bound parameters",
			jsonPathFilters: []string{"it's:' OR 1=1 --::string", "it's:' OR 1=1 --::string::like"},
			column:          "data",
			want:            "data @> ?::jsonb AND jsonb_extract_path_text(data, ?) LIKE ?",
			wantVars:        []any{`{"it's":"' OR 1=1 --"}`, "it's", "' OR 1=1 --"},
		},
		{
			name:            "LIKE Filter",
			jsonPathFilters: []string{"grains.os:RedHat%::string::like"},
			column:          "data",
			want:            "jsonb_extract_path_text(data, ?, ?) LIKE ?",
			wantVars:        []any{`grains`, `os`, `RedHat%`},
			wantErr:         false,
		},
		{
			name:            "NOT LIKE Filter",
			jsonPathFilters: []string{"grains.kernel:%windows%::string::not_like"},
			column:          "data",
			want:            "jsonb_extract_path_text(data, ?, ?) NOT LIKE ?",
			wantVars:        []any{`grains`, `kernel`, `%windows%`},
			wantErr:         false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BuildJSONPathWhere(tt.jsonPathFilters, tt.column)
			if (err != nil) != tt.wantErr {
				t.Errorf("BuildJSONPathWhere() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got.SQL != tt.want {
				t.Errorf("BuildJSONPathWhere() = %v, want %v", got.SQL, tt.want)
			}
			if !reflect.DeepEqual(got.Vars, tt.wantVars) {
				t.Errorf("BuildJSONPathWhere() vars = %q, want %q", got.Vars, tt.wantVars)
			}
		})
	}
}
