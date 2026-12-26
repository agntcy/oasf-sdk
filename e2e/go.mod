module github.com/agntcy/oasf-sdk/e2e

go 1.26.12

require (
	buf.build/gen/go/agntcy/oasf-sdk/grpc/go v1.6.2-20261126120152-485fe04ba76e.1
	buf.build/gen/go/agntcy/oasf-sdk/protocolbuffers/go v1.36.12-20261218163345-397dd5927399.2
	github.com/agntcy/oasf-sdk/pkg v1.4.0
	github.com/onsi/ginkgo/v2 v2.22.0
	github.com/onsi/gomega v1.36.1
	google.golang.org/grpc v1.85.0
)

require (
	buf.build/gen/go/agntcy/oasf/protocolbuffers/go v1.36.12-20261211141809-7c1dded1dcd7.2 // indirect
	github.com/Masterminds/semver/v3 v3.4.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-task/slim-sprig/v3 v3.0.0 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/google/pprof v0.0.0-20241029153458-d1b30febd7db // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/tools v0.52.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260817212433-ac3dfec99bb1 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/agntcy/oasf-sdk/pkg => ../pkg
