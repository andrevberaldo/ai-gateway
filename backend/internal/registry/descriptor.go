package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"

	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

const maxDescriptorBytes = 4 << 20

// Fetched is a service's descriptor, already validated.
type Fetched struct {
	Kind            string
	Body            json.RawMessage
	Summary         json.RawMessage
	ProtocolVersion string
	Name            string
	Description     string
}

func (f Fetched) Hash() string {
	sum := sha256.Sum256(f.Body)
	return hex.EncodeToString(sum[:])
}

// Fetcher fetches and validates the descriptor for each service type.
type Fetcher struct {
	HTTP *http.Client
}

func (f *Fetcher) Fetch(ctx context.Context, typ store.ServiceType, baseURL, descriptorURL string) (Fetched, error) {
	switch typ {
	case store.TypeA2A:
		return f.fetchAgentCard(ctx, baseURL)
	case store.TypeMCP:
		return f.fetchMCP(ctx, baseURL)
	case store.TypeREST:
		return f.fetchOpenAPI(ctx, descriptorURL)
	}
	return Fetched{}, fmt.Errorf("unknown type %q", typ)
}

func (f *Fetcher) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := f.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s returned %d", u, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxDescriptorBytes))
}

// ---------- A2A ----------

type agentSummary struct {
	Skills       []skillSummary        `json:"skills"`
	Capabilities a2a.AgentCapabilities `json:"capabilities"`
	Interfaces   []string              `json:"interfaces"`
}

type skillSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (f *Fetcher) fetchAgentCard(ctx context.Context, baseURL string) (Fetched, error) {
	raw, err := f.get(ctx, strings.TrimRight(baseURL, "/")+"/.well-known/agent-card.json")
	if err != nil {
		return Fetched{}, fmt.Errorf("fetching Agent Card: %w", err)
	}
	var card a2a.AgentCard
	if err := json.Unmarshal(raw, &card); err != nil {
		return Fetched{}, fmt.Errorf("invalid Agent Card: %w", err)
	}
	if _, err := JSONRPCInterface(&card); err != nil {
		return Fetched{}, err
	}
	if strings.TrimSpace(card.Name) == "" {
		return Fetched{}, fmt.Errorf("Agent Card has no name")
	}
	sum := agentSummary{Capabilities: card.Capabilities}
	for _, s := range card.Skills {
		sum.Skills = append(sum.Skills, skillSummary{ID: s.ID, Name: s.Name, Description: s.Description})
	}
	for _, i := range card.SupportedInterfaces {
		sum.Interfaces = append(sum.Interfaces, fmt.Sprintf("%s %s", i.ProtocolBinding, i.ProtocolVersion))
	}
	body, _ := json.Marshal(card) // normalized
	return Fetched{
		Kind: "agent_card", Body: body, Summary: store.MustJSON(sum),
		ProtocolVersion: string(a2a.Version), Name: card.Name, Description: card.Description,
	}, nil
}

// JSONRPCInterface returns the card's JSON-RPC v1.0 interface, the one the proxy uses in the MVP.
func JSONRPCInterface(card *a2a.AgentCard) (*a2a.AgentInterface, error) {
	for _, i := range card.SupportedInterfaces {
		if i == nil || i.ProtocolBinding != a2a.TransportProtocolJSONRPC {
			continue
		}
		if i.ProtocolVersion != a2a.Version {
			continue
		}
		if _, err := url.ParseRequestURI(i.URL); err != nil {
			return nil, fmt.Errorf("JSON-RPC interface has an invalid URL: %q", i.URL)
		}
		return i, nil
	}
	return nil, fmt.Errorf("the Agent Card needs a JSONRPC interface with protocolVersion %s", a2a.Version)
}

// ---------- MCP ----------

type mcpSummary struct {
	Server          *mcp.Implementation `json:"server,omitempty"`
	ProtocolVersion string              `json:"protocol_version"`
	Tools           []toolSummary       `json:"tools"`
}

type toolSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (f *Fetcher) fetchMCP(ctx context.Context, endpoint string) (Fetched, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "ai-gateway", Version: "0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: endpoint, HTTPClient: f.HTTP, MaxRetries: -1,
	}, nil)
	if err != nil {
		return Fetched{}, fmt.Errorf("connecting to MCP: %w", err)
	}
	defer session.Close()

	var tools []*mcp.Tool
	var cursor string
	for page := 0; page < 20; page++ {
		res, err := session.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
		if err != nil {
			return Fetched{}, fmt.Errorf("tools/list: %w", err)
		}
		tools = append(tools, res.Tools...)
		if res.NextCursor == "" {
			break
		}
		cursor = res.NextCursor
	}

	sum := mcpSummary{Tools: []toolSummary{}}
	name := ""
	if init := session.InitializeResult(); init != nil {
		sum.Server = init.ServerInfo
		sum.ProtocolVersion = init.ProtocolVersion
		if init.ServerInfo != nil {
			name = init.ServerInfo.Name
		}
	}
	for _, t := range tools {
		sum.Tools = append(sum.Tools, toolSummary{Name: t.Name, Description: t.Description})
	}
	body := store.MustJSON(map[string]any{"server": sum.Server, "protocolVersion": sum.ProtocolVersion, "tools": tools})
	return Fetched{
		Kind: "mcp_discovery", Body: body, Summary: store.MustJSON(sum),
		ProtocolVersion: sum.ProtocolVersion, Name: name,
	}, nil
}

// ---------- REST (OpenAPI) ----------

type restSummary struct {
	OpenAPI    string             `json:"openapi"`
	Title      string             `json:"title"`
	Version    string             `json:"version"`
	Operations []OperationSummary `json:"operations"`
}

type OperationSummary struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	OperationID string `json:"operation_id,omitempty"`
	Summary     string `json:"summary,omitempty"`
}

var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

func (f *Fetcher) fetchOpenAPI(ctx context.Context, descriptorURL string) (Fetched, error) {
	if descriptorURL == "" {
		return Fetched{}, fmt.Errorf("descriptor_url is required for REST: point it to the OpenAPI 3.x document")
	}
	raw, err := f.get(ctx, descriptorURL)
	if err != nil {
		return Fetched{}, fmt.Errorf("fetching OpenAPI: %w", err)
	}
	return ParseOpenAPI(raw)
}

// ParseOpenAPI accepts JSON or YAML and validates the minimum of an OpenAPI 3.x document.
func ParseOpenAPI(raw []byte) (Fetched, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return Fetched{}, fmt.Errorf("unreadable OpenAPI: %w", err)
	}
	version, _ := doc["openapi"].(string)
	if !strings.HasPrefix(version, "3.") {
		return Fetched{}, fmt.Errorf("the document must be OpenAPI 3.x (openapi field)")
	}
	info, _ := doc["info"].(map[string]any)
	title, _ := info["title"].(string)
	apiVersion, _ := info["version"].(string)
	desc, _ := info["description"].(string)
	paths, _ := doc["paths"].(map[string]any)
	if len(paths) == 0 {
		return Fetched{}, fmt.Errorf("the OpenAPI document has no operations in paths")
	}
	sum := restSummary{OpenAPI: version, Title: title, Version: apiVersion, Operations: []OperationSummary{}}
	for p, item := range paths {
		ops, _ := item.(map[string]any)
		for _, m := range httpMethods {
			op, ok := ops[m].(map[string]any)
			if !ok {
				continue
			}
			id, _ := op["operationId"].(string)
			s, _ := op["summary"].(string)
			sum.Operations = append(sum.Operations, OperationSummary{Method: strings.ToUpper(m), Path: p, OperationID: id, Summary: s})
		}
	}
	if len(sum.Operations) == 0 {
		return Fetched{}, fmt.Errorf("the OpenAPI document has no operations in paths")
	}
	sort.Slice(sum.Operations, func(i, j int) bool {
		a, b := sum.Operations[i], sum.Operations[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Method < b.Method
	})
	body, err := json.Marshal(doc)
	if err != nil {
		return Fetched{}, fmt.Errorf("OpenAPI could not be converted to JSON: %w", err)
	}
	return Fetched{
		Kind: "openapi", Body: body, Summary: store.MustJSON(sum),
		ProtocolVersion: version, Name: title, Description: desc,
	}, nil
}
