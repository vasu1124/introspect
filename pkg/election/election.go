// Package election demonstrates Kubernetes leader election: every replica
// competes for one Lease object; exactly one of them holds it at a time.
// Scale the deployment and watch which pod is the leader on /election.
package election

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/kube"
	"github.com/vasu1124/introspect/pkg/logger"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
)

// Handler implements handler.Handler for the election endpoint.
type Handler struct {
	hostname string
	// elector is nil when no cluster is reachable. It is safe for
	// concurrent use, so we ask it directly who the leader is.
	elector *leaderelection.LeaderElector
}

// New creates a new election handler.
func New() *Handler {
	h := &Handler{}

	hostname, err := os.Hostname()
	if err != nil {
		logger.Log.Error(err, "[election] unable to get hostname")
		hostname = "unknown"
	}
	h.hostname = hostname // in a pod, the hostname is the pod name

	client, err := kube.Clientset()
	if err != nil {
		logger.Log.Info("[election] disabled, no cluster", "reason", err.Error())
		return h
	}

	// The Lease object all replicas compete for.
	lock := &resourcelock.LeaseLock{
		LeaseMeta: metav1.ObjectMeta{
			Name:      "election.introspect.actvirtual.com",
			Namespace: kube.Namespace(),
		},
		Client:     client.CoordinationV1(),
		LockConfig: resourcelock.ResourceLockConfig{Identity: hostname},
	}

	h.elector, err = leaderelection.NewLeaderElector(leaderelection.LeaderElectionConfig{
		Lock:            lock,
		ReleaseOnCancel: true,             // give up the lease on shutdown so another pod takes over fast
		LeaseDuration:   15 * time.Second, // how long a lease is valid without renewal
		RenewDeadline:   10 * time.Second, // the leader must renew within this time
		RetryPeriod:     2 * time.Second,  // how often non-leaders try to acquire
		Callbacks: leaderelection.LeaderCallbacks{
			OnStartedLeading: func(ctx context.Context) { logger.Log.Info("[election] got leadership") },
			OnStoppedLeading: func() { logger.Log.Info("[election] lost leadership") },
			OnNewLeader: func(identity string) {
				logger.Log.Info("[election] leadership is with", "leader", identity)
			},
		},
	})
	if err != nil {
		logger.Log.Error(err, "[election] cannot create leader elector")
	}
	return h
}

// Name implements handler.Handler.
func (h *Handler) Name() string {
	return "election"
}

// RegisterRoutes implements handler.Handler.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, ctx context.Context) {
	mux.HandleFunc("GET /election", h.ServeHTTP)
	logger.Log.Info("[election] registered /election")

	// Compete for leadership until the server shuts down.
	if h.elector != nil {
		go h.elector.Run(ctx)
	}
}

// ServeHTTP handles the election page request.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	leaderName := ""
	isLeader := false
	if h.elector != nil {
		leaderName = h.elector.GetLeader()
		isLeader = h.elector.IsLeader()
	}

	data := struct {
		assets.CommonData
		Leader     bool
		Fail       bool // true while no leader is known (no cluster, or still electing)
		LeaderName string
		Hostname   string
	}{
		CommonData: assets.Common(),
		Leader:     isLeader,
		Fail:       leaderName == "",
		LeaderName: leaderName,
		Hostname:   h.hostname,
	}

	if err := assets.ExecuteTemplate(w, "leadership.html", data); err != nil {
		logger.Log.Error(err, "[election] executing template")
	}
}

// Ensure Handler implements handler.Handler.
var _ handler.Handler = (*Handler)(nil)
