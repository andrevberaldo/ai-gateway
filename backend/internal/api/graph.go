package api

import (
	"net/http"

	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

// GraphNode e GraphEdge seguem o formato que o React Flow espera; o layout
// (posições) fica por conta do front.
type GraphNode struct {
	ID   string    `json:"id"`
	Data NodeData  `json:"data"`
	Role GraphRole `json:"role"`
}

type NodeData struct {
	Kind      string `json:"kind"` // service | client
	EntityID  string `json:"entity_id"`
	Type      string `json:"type"` // a2a | mcp | rest | app | user
	Namespace string `json:"namespace"`
	Alias     string `json:"alias"`
	Name      string `json:"name"`
	Status    string `json:"status"`
}

type GraphRole string

const (
	RoleCenter    GraphRole = "center"
	RoleOutbound  GraphRole = "outbound"  // o agente consome
	RoleInbound   GraphRole = "inbound"   // consomem o serviço
	RoleAvailable GraphRole = "available" // pode ser habilitado
	RoleNode      GraphRole = "node"      // grafo geral
)

type GraphEdge struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Target string `json:"target"`
	Data   struct {
		ConnectionID string `json:"connection_id,omitempty"`
		Status       string `json:"status"` // active | inactive | available
	} `json:"data"`
}

type Graph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

func serviceNode(s store.Service, role GraphRole) GraphNode {
	return GraphNode{ID: "service:" + s.ID, Role: role, Data: NodeData{
		Kind: store.KindService, EntityID: s.ID, Type: string(s.Type), Namespace: s.Namespace,
		Alias: s.Alias, Name: s.Name, Status: s.Status,
	}}
}

func clientNode(c store.Client, role GraphRole) GraphNode {
	return GraphNode{ID: "client:" + c.ID, Role: role, Data: NodeData{
		Kind: store.KindClient, EntityID: c.ID, Type: c.Kind, Namespace: c.Namespace,
		Alias: c.Alias, Name: c.Name, Status: c.Status,
	}}
}

func edgeFor(c store.Connection) GraphEdge {
	e := GraphEdge{ID: "conn:" + c.ID, Source: c.ConsumerKind + ":" + c.ConsumerID, Target: "service:" + c.TargetServiceID}
	e.Data.ConnectionID = c.ID
	e.Data.Status = c.Status
	return e
}

// serviceGraph é a visão por agente: o que ele consome (habilitadas), o que
// pode habilitar (disponíveis) e quem consome ele (entrada).
func (a *API) serviceGraph(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	ctx := r.Context()
	center, err := a.loadService(r)
	if err != nil {
		return err
	}
	svcs, err := a.Store.ListServices(ctx, store.ServiceFilter{})
	if err != nil {
		return err
	}
	clients, err := a.Store.ListClients(ctx)
	if err != nil {
		return err
	}
	svcByID := map[string]store.Service{}
	for _, s := range svcs {
		svcByID[s.ID] = s
	}
	clientByID := map[string]store.Client{}
	for _, c := range clients {
		clientByID[c.ID] = c
	}

	g := Graph{Nodes: []GraphNode{serviceNode(center, RoleCenter)}, Edges: []GraphEdge{}}
	seen := map[string]bool{"service:" + center.ID: true}
	add := func(n GraphNode) {
		if !seen[n.ID] {
			seen[n.ID] = true
			g.Nodes = append(g.Nodes, n)
		}
	}

	// Entrada: quem consome este serviço.
	inbound, err := a.Store.ListConnections(ctx, store.ConnectionFilter{TargetID: center.ID})
	if err != nil {
		return err
	}
	for _, c := range inbound {
		switch c.ConsumerKind {
		case store.KindService:
			if s, ok := svcByID[c.ConsumerID]; ok {
				add(serviceNode(s, RoleInbound))
			}
		case store.KindClient:
			if cl, ok := clientByID[c.ConsumerID]; ok {
				add(clientNode(cl, RoleInbound))
			}
		}
		g.Edges = append(g.Edges, edgeFor(c))
	}

	// Só agentes consomem: as setas de saída e as disponíveis valem para tipo a2a.
	if center.Type == store.TypeA2A {
		outbound, err := a.Store.ListConnections(ctx, store.ConnectionFilter{ConsumerKind: store.KindService, ConsumerID: center.ID})
		if err != nil {
			return err
		}
		connected := map[string]bool{}
		for _, c := range outbound {
			connected[c.TargetServiceID] = c.Status == "active"
			if s, ok := svcByID[c.TargetServiceID]; ok {
				role := RoleOutbound
				if c.Status != "active" {
					role = RoleAvailable
				}
				add(serviceNode(s, role))
			}
			g.Edges = append(g.Edges, edgeFor(c))
		}
		// Disponíveis: serviços aprovados sem conexão ainda.
		for _, s := range svcs {
			if s.ID == center.ID || !s.Reachable() {
				continue
			}
			if _, has := connected[s.ID]; has {
				continue
			}
			add(serviceNode(s, RoleAvailable))
			e := GraphEdge{ID: "avail:" + s.ID, Source: "service:" + center.ID, Target: "service:" + s.ID}
			e.Data.Status = "available"
			g.Edges = append(g.Edges, e)
		}
	}
	httpx.JSON(w, http.StatusOK, g)
	return nil
}

// globalGraph mostra todos os serviços, clientes e conexões.
func (a *API) globalGraph(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	ctx := r.Context()
	svcs, err := a.Store.ListServices(ctx, store.ServiceFilter{})
	if err != nil {
		return err
	}
	clients, err := a.Store.ListClients(ctx)
	if err != nil {
		return err
	}
	conns, err := a.Store.ListConnections(ctx, store.ConnectionFilter{})
	if err != nil {
		return err
	}
	g := Graph{Nodes: []GraphNode{}, Edges: []GraphEdge{}}
	for _, s := range svcs {
		g.Nodes = append(g.Nodes, serviceNode(s, RoleNode))
	}
	for _, c := range clients {
		g.Nodes = append(g.Nodes, clientNode(c, RoleNode))
	}
	for _, c := range conns {
		g.Edges = append(g.Edges, edgeFor(c))
	}
	httpx.JSON(w, http.StatusOK, g)
	return nil
}
