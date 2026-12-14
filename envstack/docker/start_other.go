//go:build !unix

package docker

import "errors"

func startDaemon(path, log string) (<-chan error, error) {
	return nil, errors.New("starting dockerd isn't supported on this system")
}

func daemonRunning() bool { return false }
