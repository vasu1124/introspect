// Package network collects the container's DNS config and network interfaces
// once at startup (they don't change while the process runs).
package network

import (
	"net"
	"os"

	"github.com/vasu1124/introspect/pkg/logger"
)

// Data holds the network information shown on the environ page.
type Data struct {
	ResolvConf string
	Interfaces []net.Interface
}

// NetworkData is filled once at startup.
var NetworkData Data

func init() {
	if resolvConf, err := os.ReadFile("/etc/resolv.conf"); err == nil {
		NetworkData.ResolvConf = string(resolvConf)
	} else {
		logger.Log.Error(err, "[network] reading /etc/resolv.conf")
	}

	if ifaces, err := net.Interfaces(); err == nil {
		NetworkData.Interfaces = ifaces
	} else {
		logger.Log.Error(err, "[network] listing interfaces")
	}
}
