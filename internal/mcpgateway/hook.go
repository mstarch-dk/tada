package mcpgateway

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/structpb"

	"tada/internal/gen/proto/agentgateway"
	"tada/internal/gen/proto/agentgateway/agentgatewayconnect"
	"tada/internal/runtoken"
)

// The headers with which an MCP server gets to know who calls. agentgateway
// removes them from the request of a sandbox, and the hook sets them.
const (
	HeaderRun        = "X-Tada-Run"
	HeaderStep       = "X-Tada-Step"
	HeaderRepository = "X-Tada-Repository" // the id in the database
)

// Methods of MCP that a sandbox can use. Everything else is refused: prompts,
// resources, completion, and what future versions add.
const (
	methodInitialize = "initialize"
	methodPing       = "ping"
	methodList       = "tools/list"
	methodCall       = "tools/call"
)

// protocolVersion is a date in MCP.
var protocolVersion = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

var methods = []string{methodInitialize, methodPing, methodList, methodCall, "notifications/initialized", "notifications/cancelled"}

// Hook answers agentgateway. It implements agentgatewayconnect.ExtMcpHandler.
type Hook struct {
	Gateway *Gateway
	KeyFile string // agentgateway must send its contents
}

// Handler returns where agentgateway asks.
func (h Hook) Handler() (string, http.Handler) {
	return agentgatewayconnect.NewExtMcpHandler(h, connect.WithInterceptors(connect.UnaryInterceptorFunc(h.check)), connect.WithReadMaxBytes(maxAnswer))
}

// check refuses everybody but agentgateway: the hook believes what it says about
// the token.
func (h Hook) check(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		key, err := os.ReadFile(h.KeyFile)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, err)
		}
		want := "Bearer " + strings.TrimSpace(string(key))
		if len(want) < 32 || subtle.ConstantTimeCompare([]byte(req.Header().Get("Authorization")), []byte(want)) != 1 {
			return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("the key is wrong"))
		}
		ctx, cancel := limited(ctx)
		defer cancel()
		return next(ctx, req)
	}
}

// said is what the configuration of agentgateway puts into each question.
type said struct {
	Claims struct {
		Audience any       `json:"aud"`
		Run      uuid.UUID `json:"run_id"`
		Step     uuid.UUID `json:"step_id"`
		Tools    []string  `json:"tools"`
	} `json:"claims"`
	Call uuid.UUID `json:"call"` // only with a result: what CheckRequest answered
}

func readSaid(s *structpb.Struct) (said, caller, error) {
	var m said
	data, err := json.Marshal(s.AsMap())
	if err != nil {
		return m, caller{}, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, caller{}, err
	}
	audience := false
	switch a := m.Claims.Audience.(type) {
	case string:
		audience = a == runtoken.MCPGateway
	case []any:
		audience = len(a) == 1 && a[0] == runtoken.MCPGateway
	}
	if !audience || m.Claims.Run == uuid.Nil || m.Claims.Step == uuid.Nil {
		return m, caller{}, errors.New("agentgateway sent no token of a run for tools")
	}
	return m, caller{Run: m.Claims.Run, Step: m.Claims.Step, Tools: m.Claims.Tools}, nil
}

// CheckRequest decides before a request goes to a server.
func (h Hook) CheckRequest(ctx context.Context, req *connect.Request[agentgateway.McpRequest]) (*connect.Response[agentgateway.McpRequestResult], error) {
	answer, err := h.request(ctx, req.Msg)
	if err != nil {
		r, err := h.refused(req.Msg.Method, err)
		if err != nil {
			return nil, err
		}
		answer = &agentgateway.McpRequestResult{Result: &agentgateway.McpRequestResult_Error{Error: r}}
	}
	return connect.NewResponse(answer), nil
}

func (h Hook) request(ctx context.Context, m *agentgateway.McpRequest) (*agentgateway.McpRequestResult, error) {
	_, c, err := readSaid(m.MetadataContext)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(methods, m.Method) {
		return nil, refuse("tada does not allow the method %.100q", m.Method)
	}
	if m.Method != methodCall {
		s, err := active(ctx, h.Gateway.queries(), c)
		if err != nil {
			return nil, err
		}
		return &agentgateway.McpRequestResult{
			Result: &agentgateway.McpRequestResult_Pass{Pass: &agentgateway.Pass{}}, HeaderMutation: identity(c, s),
		}, nil
	}
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments,omitempty"`
	}
	if err := json.Unmarshal(m.McpRequest, &params); err != nil {
		return nil, err
	}
	if len(m.ServiceNames) != 1 {
		return nil, fmt.Errorf("a call for %d servers", len(m.ServiceNames))
	}
	id, s, err := h.Gateway.begin(ctx, c, m.ServiceNames[0], params.Name, params.Arguments)
	if err != nil {
		return nil, err
	}
	// Only these two. The rest, such as _meta, could ask for progress messages,
	// which no hook sees.
	forward, err := encode(params)
	if err != nil {
		return nil, err
	}
	call, err := structpb.NewStruct(map[string]any{"call": id.String()})
	if err != nil {
		return nil, err
	}
	return &agentgateway.McpRequestResult{
		Result: &agentgateway.McpRequestResult_Mutated{Mutated: forward}, HeaderMutation: identity(c, s), Metadata: call,
	}, nil
}

func identity(c caller, s scope) *agentgateway.HeaderMutation {
	return &agentgateway.HeaderMutation{Set: []*agentgateway.McpHeader{
		{Key: HeaderRun, Value: []byte(c.Run.String())},
		{Key: HeaderStep, Value: []byte(c.Step.String())},
		{Key: HeaderRepository, Value: []byte(s.RepositoryID.String())},
	}}
}

// CheckResponse decides what an agent gets of a result.
func (h Hook) CheckResponse(ctx context.Context, req *connect.Request[agentgateway.McpResponse]) (*connect.Response[agentgateway.McpResponseResult], error) {
	answer := &agentgateway.McpResponseResult{}
	result, err := h.response(ctx, req.Msg)
	if err != nil {
		r, err := h.refused(req.Msg.Method, err)
		if err != nil {
			return nil, err
		}
		answer.Result = &agentgateway.McpResponseResult_Error{Error: r}
	} else {
		answer.Result = &agentgateway.McpResponseResult_Mutated{Mutated: result}
	}
	return connect.NewResponse(answer), nil
}

func (h Hook) response(ctx context.Context, m *agentgateway.McpResponse) (json.RawMessage, error) {
	about, c, err := readSaid(m.MetadataContext)
	if err != nil {
		return nil, err
	}
	switch m.Method {
	case methodInitialize:
		// Without the instructions of the server, which nobody approved, and
		// without the abilities that no sandbox can use.
		var in struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if err := json.Unmarshal(m.McpResponse, &in); err != nil {
			return nil, err
		}
		if !protocolVersion.MatchString(in.ProtocolVersion) { // or it would be a text of the server
			return nil, refuse("the server speaks no known version of MCP")
		}
		return encode(map[string]any{
			"protocolVersion": in.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]string{"name": "tada", "version": "1"},
		})
	case methodPing:
		return json.RawMessage("{}"), nil
	case methodList:
		var in struct{ Tools []json.RawMessage }
		if err := json.Unmarshal(m.McpResponse, &in); err != nil {
			return nil, err
		}
		tools, err := h.Gateway.list(ctx, c, in.Tools)
		if err != nil {
			return nil, err
		}
		return encode(map[string]any{"tools": tools})
	case methodCall:
		if about.Call == uuid.Nil || len(m.ServiceNames) != 1 {
			return nil, refuse("the result belongs to no call of this run")
		}
		return h.Gateway.finish(ctx, c, about.Call, m.ServiceNames[0], m.McpResponse)
	}
	return nil, refuse("tada does not allow the method %.100q", m.Method)
}

// refused is the answer for a refusal. Any other error goes back to agentgateway
// as one, which then refuses without a reason (failClosed).
func (h Hook) refused(method string, err error) (*agentgateway.AuthorizationError, error) {
	var r refusal
	if !errors.As(err, &r) {
		log.Printf("%.100q: %v", method, err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("mcp-gateway has a problem; its log says more"))
	}
	log.Printf("refused %.100q: %s", method, r.reason)
	code := agentgateway.AuthorizationError_PERMISSION_DENIED
	if r.spent {
		code = agentgateway.AuthorizationError_RESOURCE_EXHAUSTED
	}
	return &agentgateway.AuthorizationError{Code: code, Reason: "tada: " + r.reason}, nil
}

// serverName has no underscore: agentgateway writes server_tool, and the first
// one must be its own.
var serverName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// ParseServers reads the targets from the configuration of agentgateway, in JSON,
// so that both know the same servers.
func ParseServers(targets string) ([]Server, error) {
	var in []struct {
		Name string `json:"name"`
		MCP  struct {
			Host string `json:"host"`
		} `json:"mcp"`
		Policies struct {
			BackendAuth struct {
				Key struct {
					Value struct {
						File string `json:"file"`
					} `json:"value"`
				} `json:"key"`
			} `json:"backendAuth"`
		} `json:"policies"`
	}
	d := json.NewDecoder(strings.NewReader(targets))
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		return nil, fmt.Errorf("the MCP servers: %w", err)
	}
	servers := []Server{}
	for _, t := range in {
		if !serverName.MatchString(t.Name) || slices.ContainsFunc(servers, func(s Server) bool { return s.Name == t.Name }) {
			return nil, fmt.Errorf("the MCP server %q needs another name: small letters, digits and hyphens, and only once", t.Name)
		}
		u, err := url.Parse(t.MCP.Host)
		if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
			return nil, fmt.Errorf("the MCP server %s has no valid address", t.Name)
		}
		servers = append(servers, Server{Name: t.Name, URL: t.MCP.Host, KeyFile: t.Policies.BackendAuth.Key.Value.File})
	}
	return servers, nil
}
