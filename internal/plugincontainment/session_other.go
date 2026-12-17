//go:build !windows

package plugincontainment

import "context"

func Launch(context.Context, Config) (Session, error) { return nil, ErrIsolation }
