package kubernetes

import (
	"context"
	"net"
	"path/filepath"
	"strings"

	"github.com/trustabl/shadow-ai/connector"
)

// The in-cluster service account's files.
const (
	inClusterToken = "/var/run/secrets/kubernetes.io/serviceaccount/token"
	inClusterCA    = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
)

// Detect finds where a cluster is named on this machine: the first file of
// KUBECONFIG, else ~/.kube/config (each by its current context), else the
// service account of a pod it runs in. It reads those files and nothing else:
// no command runs, no cluster is called, and the TRUSTABL_CLUSTER_KUBERNETES_*
// variables and the keychain are the detect package's. A cluster has no
// credential form, so it returns settings only.
func (*Connector) Detect(_ context.Context, env connector.Env) (connector.Availability, error) {
	if v, ok := env.Getenv("KUBECONFIG"); ok {
		if first := firstPath(v, env.GOOS); first != "" {
			if a, ok := fromFile(env, first, connector.Probe{Kind: connector.ProbeEnv, Name: "KUBECONFIG"}, "KUBECONFIG"); ok {
				return a, nil
			}
		}
	}
	if env.Home != "" {
		path := filepath.Join(env.Home, ".kube", "config")
		if a, ok := fromFile(env, path, connector.Probe{Kind: connector.ProbeFile, Name: "~/.kube/config"}, "~/.kube/config"); ok {
			return a, nil
		}
	}
	return inCluster(env), nil
}

// firstPath is the first file of a KUBECONFIG list.
func firstPath(v, goos string) string {
	sep := string(filepath.ListSeparator)
	switch goos {
	case "windows":
		sep = ";"
	case "":
	default:
		sep = ":"
	}
	first, _, _ := strings.Cut(v, sep)
	return strings.TrimSpace(first)
}

// fromFile reads a kubeconfig and returns its current context's settings.
func fromFile(env connector.Env, path string, signal connector.Probe, from string) (connector.Availability, bool) {
	data, err := env.ReadFile(path)
	if err != nil || len(data) > maxFile {
		return connector.Availability{}, false
	}
	root, err := parseKubeconfig(data)
	if err != nil {
		return connector.Availability{}, false
	}
	kc, err := pick(root, "")
	if err != nil {
		return connector.Availability{}, false
	}
	settings := map[string]string{"kubeconfig": path}
	if name := sanitizeName(kc.clusterName); name != "" {
		settings["name"] = name
	}
	return connector.Availability{
		Detected: true,
		Signals:  []connector.Probe{signal},
		From:     from,
		Settings: settings,
	}, true
}

// inCluster reads the signs of a pod: the service's address in the
// environment, and the account's token and certificate authority files.
func inCluster(env connector.Env) connector.Availability {
	host, _ := env.Getenv("KUBERNETES_SERVICE_HOST")
	port, _ := env.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return connector.Availability{}
	}
	// Env offers no stat, only a read, so each file is read and the content is
	// dropped at once (not held, not logged): it is checked for existence only.
	if _, err := env.ReadFile(inClusterToken); err != nil {
		return connector.Availability{}
	}
	if _, err := env.ReadFile(inClusterCA); err != nil {
		return connector.Availability{}
	}
	return connector.Availability{
		Detected: true,
		Signals:  []connector.Probe{{Kind: connector.ProbeEnv, Name: "KUBERNETES_SERVICE_HOST"}},
		From:     "the in-cluster service account",
		Settings: map[string]string{
			"name":       "in-cluster",
			"api_url":    "https://" + net.JoinHostPort(host, port),
			"token_file": inClusterToken,
			"ca_file":    inClusterCA,
		},
	}
}
