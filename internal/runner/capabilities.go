package runner

import "fmt"

const (
	CostGateway    = "gateway"
	CostEstimated  = "estimated"
	CostSelfReport = "self_reported"
	AdapterClaude  = "claude-code"
	AdapterCursor  = "cursor-cli"
	AdapterNative  = "native"
	AdapterCloud   = "cursor-cloud"
)

// Capabilities are declared by each adapter. The runner does not assume them.
type Capabilities struct {
	ID              string
	GatewayRoutable bool
	CostSource      string
	RemoteExecution bool
}

func LookupCapabilities(adapter string) (Capabilities, error) {
	switch adapter {
	case AdapterClaude:
		return Capabilities{ID: AdapterClaude, GatewayRoutable: true, CostSource: CostGateway}, nil
	case AdapterNative:
		return Capabilities{ID: AdapterNative, GatewayRoutable: true, CostSource: CostGateway}, nil
	case AdapterCursor:
		return Capabilities{ID: AdapterCursor, GatewayRoutable: false, CostSource: CostEstimated}, nil
	case AdapterCloud:
		return Capabilities{ID: AdapterCloud, GatewayRoutable: false, CostSource: CostEstimated, RemoteExecution: true}, nil
	default:
		return Capabilities{}, fmt.Errorf("unknown adapter %q", adapter)
	}
}

// ErrCursorCloudDisabled is returned when the repo has not opted in.
var ErrCursorCloudDisabled = fmt.Errorf("cursor cloud is disabled for this repo")

func CheckCursorCloud(adapter string, allow bool) error {
	caps, err := LookupCapabilities(adapter)
	if err != nil {
		return err
	}
	if caps.RemoteExecution && !allow {
		return ErrCursorCloudDisabled
	}
	return nil
}
