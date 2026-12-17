package metrics

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var grpcLatencyBuckets = []float64{
	0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
}

var (
	grpcServerHandledTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "grpc_server_handled_total",
		Help: "Total number of gRPC requests completed by the server.",
	}, []string{"method", "code"})

	grpcServerHandlingSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "grpc_server_handling_seconds",
		Help:    "gRPC server request handling duration in seconds.",
		Buckets: grpcLatencyBuckets,
	}, []string{"method"})

	grpcServerInFlight = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "grpc_server_inflight_requests",
		Help: "Number of gRPC server requests currently being processed.",
	})

	grpcClientRequestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "grpc_client_requests_total",
		Help: "Total number of gRPC client requests completed.",
	}, []string{"target", "method", "code"})

	grpcClientRequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "grpc_client_request_duration_seconds",
		Help:    "gRPC client request duration in seconds.",
		Buckets: grpcLatencyBuckets,
	}, []string{"target", "method"})
)

func init() {
	registry.MustRegister(
		grpcServerHandledTotal,
		grpcServerHandlingSeconds,
		grpcServerInFlight,
		grpcClientRequestsTotal,
		grpcClientRequestDuration,
	)
}

// ObserveGRPCServerRequest records one finished server-side gRPC call.
func ObserveGRPCServerRequest(method string, code codes.Code, duration time.Duration) {
	label := grpcMethodLabel(method)
	grpcServerHandledTotal.WithLabelValues(label, code.String()).Inc()
	grpcServerHandlingSeconds.WithLabelValues(label).Observe(duration.Seconds())
}

// GRPCServerInFlightInc increments the in-flight gRPC server request gauge.
func GRPCServerInFlightInc() {
	grpcServerInFlight.Inc()
}

// GRPCServerInFlightDec decrements the in-flight gRPC server request gauge.
func GRPCServerInFlightDec() {
	grpcServerInFlight.Dec()
}

// GRPCUnaryClientInterceptor returns a gRPC client interceptor recording client
// request counters and latency for the given dependency target name.
func GRPCUnaryClientInterceptor(target string) grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context,
		method string,
		req, reply any,
		cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker,
		opts ...grpc.CallOption,
	) error {
		start := time.Now()
		err := invoker(ctx, method, req, reply, cc, opts...)

		label := grpcMethodLabel(method)
		code := status.Code(err)
		grpcClientRequestsTotal.WithLabelValues(target, label, code.String()).Inc()
		grpcClientRequestDuration.WithLabelValues(target, label).Observe(time.Since(start).Seconds())

		return err
	}
}
