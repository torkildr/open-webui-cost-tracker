package config

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

var dbVars = []string{
	"DATABASE_URL", "DATABASE_TYPE", "DATABASE_HOST", "DATABASE_PORT", "DATABASE_USER",
	"DATABASE_PASSWORD", "DATABASE_NAME", "DATABASE_SSLMODE", "DATABASE_SCHEMA",
}

// setDBEnv clears all database variables (the dev container sets some), then
// applies env.
func setDBEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range dbVars {
		t.Setenv(k, "")
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
}

type conn struct {
	host, user, password, database, searchPath string
	port                                       uint16
	tls                                        bool
}

func parsed(t *testing.T, dsn string) conn {
	t.Helper()
	c, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("pgx cannot parse %q: %v", dsn, err)
	}
	return conn{
		host: c.Host, port: c.Port, user: c.User, password: c.Password, database: c.Database,
		searchPath: c.RuntimeParams["search_path"], tls: c.TLSConfig != nil,
	}
}

func TestDatabaseURL(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want conn
	}{
		{
			name: "url only",
			env:  map[string]string{"DATABASE_URL": "postgresql://ow:secret@db.internal:6543/openwebui?sslmode=disable"},
			want: conn{host: "db.internal", port: 6543, user: "ow", password: "secret", database: "openwebui"},
		},
		{
			name: "split variables only, Open WebUI names",
			env: map[string]string{
				"DATABASE_TYPE": "postgresql", "DATABASE_HOST": "db", "DATABASE_PORT": "5433",
				"DATABASE_USER": "ow", "DATABASE_PASSWORD": "secret", "DATABASE_NAME": "openwebui",
				"DATABASE_SSLMODE": "disable",
			},
			want: conn{host: "db", port: 5433, user: "ow", password: "secret", database: "openwebui"},
		},
		{
			name: "default port",
			env:  map[string]string{"DATABASE_HOST": "db", "DATABASE_NAME": "x", "DATABASE_SSLMODE": "disable"},
			want: conn{host: "db", port: 5432, database: "x"},
		},
		{
			name: "password from a secret overrides the url",
			env: map[string]string{
				"DATABASE_URL":      "postgres://ow@db:5432/openwebui?sslmode=disable",
				"DATABASE_PASSWORD": "from-secret",
			},
			want: conn{host: "db", port: 5432, user: "ow", password: "from-secret", database: "openwebui"},
		},
		{
			name: "host and port override independently",
			env:  map[string]string{"DATABASE_URL": "postgresql://ow:pw@old:6000/db?sslmode=disable", "DATABASE_HOST": "new"},
			want: conn{host: "new", port: 6000, user: "ow", password: "pw", database: "db"},
		},
		{
			name: "special characters in the password are escaped",
			env: map[string]string{
				"DATABASE_HOST": "db", "DATABASE_USER": "ow", "DATABASE_NAME": "x",
				"DATABASE_PASSWORD": `p@ss:w/rd?#%&=`, "DATABASE_SSLMODE": "disable",
			},
			want: conn{host: "db", port: 5432, user: "ow", password: `p@ss:w/rd?#%&=`, database: "x"},
		},
		{
			name: "ipv6 host",
			env:  map[string]string{"DATABASE_HOST": "::1", "DATABASE_NAME": "x", "DATABASE_SSLMODE": "disable"},
			want: conn{host: "::1", port: 5432, database: "x"},
		},
		{
			name: "schema becomes search_path",
			env:  map[string]string{"DATABASE_URL": "postgresql://ow@db/x?sslmode=disable", "DATABASE_SCHEMA": "webui"},
			want: conn{host: "db", port: 5432, user: "ow", database: "x", searchPath: "webui"},
		},
		{
			name: "sslmode require enables tls",
			env:  map[string]string{"DATABASE_HOST": "db", "DATABASE_NAME": "x", "DATABASE_SSLMODE": "require"},
			want: conn{host: "db", port: 5432, database: "x", tls: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setDBEnv(t, tt.env)
			dsn, err := databaseURL()
			if err != nil {
				t.Fatal(err)
			}
			got := parsed(t, dsn)
			// pgx fills the user from the OS when unset; only compare when expected.
			if tt.want.user == "" {
				got.user = ""
			}
			if got != tt.want {
				t.Errorf("got %+v\nwant %+v\n(dsn %s)", got, tt.want, dsn)
			}
		})
	}
}

func TestDatabaseURLKeywordDSN(t *testing.T) {
	setDBEnv(t, map[string]string{"DATABASE_URL": "host=db dbname=x user=ow sslmode=disable"})
	dsn, err := databaseURL()
	if err != nil || dsn != "host=db dbname=x user=ow sslmode=disable" {
		t.Errorf("keyword DSN should pass through unchanged, got %q, %v", dsn, err)
	}
}

func TestDatabaseURLErrors(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"nothing set":            {},
		"only a password":        {"DATABASE_PASSWORD": "x"},
		"sqlite type":            {"DATABASE_TYPE": "sqlite", "DATABASE_HOST": "db"},
		"sqlite url":             {"DATABASE_URL": "sqlite:///data/webui.db"},
		"bad port":               {"DATABASE_HOST": "db", "DATABASE_PORT": "post"},
		"port out of range":      {"DATABASE_HOST": "db", "DATABASE_PORT": "70000"},
		"keyword dsn with parts": {"DATABASE_URL": "host=db dbname=x", "DATABASE_PASSWORD": "x"},
		"invalid url":            {"DATABASE_URL": "postgresql://ow:se%cret@db/x"},
	} {
		t.Run(name, func(t *testing.T) {
			setDBEnv(t, env)
			_, err := databaseURL()
			if err == nil {
				t.Fatal("want error")
			}
			if strings.Contains(err.Error(), "se%cret") {
				t.Errorf("error leaks the password: %v", err)
			}
		})
	}
}
