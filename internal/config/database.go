package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// databaseURL assembles the Postgres DSN. DATABASE_URL is the base; each of
// the split variables that is set overrides that component. Names match Open
// WebUI's, so its configuration can be reused (Open WebUI only applies them
// when all are set, a subset of this behavior). DATABASE_SSLMODE and the
// search_path from DATABASE_SCHEMA are tracker additions to the URL.
func databaseURL() (string, error) {
	base := os.Getenv("DATABASE_URL")
	parts := map[string]string{}
	for _, k := range []string{"HOST", "PORT", "USER", "PASSWORD", "NAME", "SSLMODE", "SCHEMA"} {
		if v := os.Getenv("DATABASE_" + k); v != "" {
			parts[k] = v
		}
	}

	if t := os.Getenv("DATABASE_TYPE"); t != "" && t != "postgres" && t != "postgresql" {
		return "", fmt.Errorf("DATABASE_TYPE %q is not supported: only Postgres", t)
	}
	if base == "" && parts["HOST"] == "" {
		return "", fmt.Errorf("DATABASE_URL or DATABASE_HOST is required")
	}

	// A keyword/value DSN ("host=… dbname=…") is passed through as-is; it
	// cannot be merged with the split variables.
	if base != "" && !strings.Contains(base, "://") {
		if len(parts) > 0 {
			return "", fmt.Errorf("DATABASE_URL must be a URL (postgresql://…) to combine it with DATABASE_* variables")
		}
		return base, nil
	}

	u := &url.URL{Scheme: "postgresql"}
	if base != "" {
		var err error
		if u, err = url.Parse(base); err != nil {
			// The parse error would echo the URL, password included.
			return "", fmt.Errorf("DATABASE_URL is not a valid URL")
		}
		if u.Scheme != "postgres" && u.Scheme != "postgresql" {
			return "", fmt.Errorf("DATABASE_URL scheme %q is not supported: only Postgres", u.Scheme)
		}
	}

	if parts["HOST"] != "" || parts["PORT"] != "" {
		host, port := u.Hostname(), u.Port()
		if v := parts["HOST"]; v != "" {
			host = v
		}
		if v := parts["PORT"]; v != "" {
			if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 65535 {
				return "", fmt.Errorf("DATABASE_PORT %q is not a valid port", v)
			}
			port = v
		}
		if port == "" {
			port = "5432"
		}
		u.Host = net.JoinHostPort(host, port)
	}

	if parts["USER"] != "" || parts["PASSWORD"] != "" {
		user := u.User.Username()
		pass, hasPass := u.User.Password()
		if v := parts["USER"]; v != "" {
			user = v
		}
		if v := parts["PASSWORD"]; v != "" {
			pass, hasPass = v, true
		}
		if hasPass {
			u.User = url.UserPassword(user, pass)
		} else {
			u.User = url.User(user)
		}
	}

	if v := parts["NAME"]; v != "" {
		u.Path = "/" + v
	}

	q := u.Query()
	if v := parts["SSLMODE"]; v != "" {
		q.Set("sslmode", v)
	}
	if v := parts["SCHEMA"]; v != "" {
		// pgx sends unknown parameters as runtime parameters: the tracker's
		// unqualified table names then resolve in Open WebUI's schema.
		q.Set("search_path", v)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
