//go:build !windows

package netutil

import "net/url"

func lookupSystemProxy(*url.URL) (*url.URL, error) {
	return nil, nil
}
