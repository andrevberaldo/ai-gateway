package proxy

// MCP facade for A2A agents.
//
// When an A2A service has mcp_export on, /s/{ns}/{alias}/mcp serves an MCP
// server (Streamable HTTP, stateless) generated from the stored Agent Card, so
// MCP-only clients such as Claude can talk to the agent. The facade is one
// more route: /a2a and the virtual card keep working unchanged.
//
// Tools:
//
//	send_message  sends a text message (A2A SendMessage) and returns the reply;
//	              context_id and task_id continue a conversation or a task
//	get_task      reads a task (A2A GetTask), for agents that answer with a
//	              task that is still running
//
// Every request goes through the same checks as the other routes (API key,
// active connection, health), and is recorded in the call log as protocol
// "mcp", method "tools/call send_message" and so on. The gateway calls the
// agent with its outbound credential, X-Gateway-Caller and the trace context.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/andrevberaldo/ai-gateway/backend/internal/httpx"
	"github.com/andrevberaldo/ai-gateway/backend/internal/obs"
	"github.com/andrevberaldo/ai-gateway/backend/internal/registry"
	"github.com/andrevberaldo/ai-gateway/backend/internal/store"
)

// Tool names of the facade.
const (
	ToolSendMessage = "send_message"
	ToolGetTask     = "get_task"
)

func (p *Proxy) mcpBridge(w http.ResponseWriter, r *http.Request, consumer store.Consumer, svc store.Service, connID string) error {
	card, err := p.storedCard(r.Context(), svc)
	if err != nil {
		return err
	}
	iface, err := registry.JSONRPCInterface(card)
	if err != nil {
		return httpx.NewError(http.StatusBadGateway, "bad_card", err.Error())
	}
	method, tool := peekMCP(r)
	if tool != "" {
		method += " " + tool
	}
	p.track(w, r, consumer, svc, connID, "mcp", method, func(w http.ResponseWriter, r *http.Request) (string, error) {
		b := &bridge{card: card}
		b.client, err = a2aclient.NewFromCard(r.Context(),
			&a2a.AgentCard{Name: card.Name, SupportedInterfaces: []*a2a.AgentInterface{iface}},
			a2aclient.WithJSONRPCTransport(&http.Client{Transport: &bridgeTransport{p: p, in: r, consumer: consumer, svc: svc}}))
		if err != nil {
			httpx.WriteError(w, httpx.NewError(http.StatusBadGateway, "bad_card", err.Error()))
			return "", nil
		}
		defer b.client.Destroy()
		server := b.server(svc)
		h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
			Stateless: true, JSONResponse: true,
			// The gateway authenticates every request with the consumer's API key.
			DisableLocalhostProtection: true,
		})
		h.ServeHTTP(w, r)
		return b.taskID, b.upstreamErr
	})
	return nil
}

// bridge serves one MCP request; it keeps what the call log needs.
type bridge struct {
	card        *a2a.AgentCard
	client      *a2aclient.Client
	taskID      string
	upstreamErr error
}

// SendMessageInput is the input of send_message.
type SendMessageInput struct {
	Message   string `json:"message" jsonschema:"the text to send to the agent"`
	ContextID string `json:"context_id,omitempty" jsonschema:"continue a conversation: the context_id of an earlier reply"`
	TaskID    string `json:"task_id,omitempty" jsonschema:"continue a task, for example one waiting for input: the task_id of an earlier reply"`
}

// GetTaskInput is the input of get_task.
type GetTaskInput struct {
	TaskID string `json:"task_id" jsonschema:"the task_id returned by send_message"`
}

// AgentReply is the structured output of both tools.
type AgentReply struct {
	// Kind is "message" (a direct answer) or "task".
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	ContextID string `json:"context_id,omitempty"`
	TaskID    string `json:"task_id,omitempty"`
	// State is the task state, such as completed, working or input-required.
	State string `json:"state,omitempty"`
}

func (b *bridge) server(svc store.Service) *mcp.Server {
	c := b.card
	s := mcp.NewServer(&mcp.Implementation{
		Name: svc.Namespace + "/" + svc.Alias, Title: c.Name, Description: c.Description,
		Version: firstNonEmpty(c.Version, "0.0.0"),
	}, &mcp.ServerOptions{Instructions: instructions(c)})

	open := true
	mcp.AddTool(s, &mcp.Tool{
		Name:        ToolSendMessage,
		Title:       "Send a message to " + c.Name,
		Description: sendDescription(c),
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: &open},
	}, b.sendMessage)
	mcp.AddTool(s, &mcp.Tool{
		Name:        ToolGetTask,
		Title:       "Read a task of " + c.Name,
		Description: "Reads the state and result of a task that " + c.Name + " returned from " + ToolSendMessage + ". Use it when the task was still running.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &open},
	}, b.getTask)
	return s
}

func (b *bridge) sendMessage(ctx context.Context, _ *mcp.CallToolRequest, in SendMessageInput) (*mcp.CallToolResult, AgentReply, error) {
	if strings.TrimSpace(in.Message) == "" {
		return errorResult("message is required"), AgentReply{}, nil
	}
	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(in.Message))
	msg.ContextID = in.ContextID
	msg.TaskID = a2a.TaskID(in.TaskID)
	b.taskID = in.TaskID
	res, err := b.client.SendMessage(ctx, &a2a.SendMessageRequest{Message: msg})
	if err != nil {
		b.upstreamErr = err
		return errorResult("the agent did not answer: " + err.Error()), AgentReply{}, nil
	}
	var out AgentReply
	switch v := res.(type) {
	case *a2a.Message:
		out = AgentReply{Kind: "message", Text: partsText(v.Parts), ContextID: v.ContextID, TaskID: string(v.TaskID)}
	case *a2a.Task:
		out = taskReply(v)
	default:
		return errorResult(fmt.Sprintf("unexpected reply from the agent: %T", res)), AgentReply{}, nil
	}
	if out.TaskID != "" {
		b.taskID = out.TaskID
	}
	return textResult(out), out, nil
}

func (b *bridge) getTask(ctx context.Context, _ *mcp.CallToolRequest, in GetTaskInput) (*mcp.CallToolResult, AgentReply, error) {
	if in.TaskID == "" {
		return errorResult("task_id is required"), AgentReply{}, nil
	}
	b.taskID = in.TaskID
	t, err := b.client.GetTask(ctx, &a2a.GetTaskRequest{ID: a2a.TaskID(in.TaskID)})
	if err != nil {
		b.upstreamErr = err
		return errorResult("could not read the task: " + err.Error()), AgentReply{}, nil
	}
	out := taskReply(t)
	return textResult(out), out, nil
}

func taskReply(t *a2a.Task) AgentReply {
	out := AgentReply{Kind: "task", ContextID: t.ContextID, TaskID: string(t.ID), State: taskState(t.Status.State)}
	var texts []string
	for _, a := range t.Artifacts {
		if s := partsText(a.Parts); s != "" {
			texts = append(texts, s)
		}
	}
	if t.Status.Message != nil {
		if s := partsText(t.Status.Message.Parts); s != "" {
			texts = append(texts, s)
		}
	}
	out.Text = strings.Join(texts, "\n\n")
	return out
}

// taskState turns TASK_STATE_INPUT_REQUIRED into input-required.
func taskState(s a2a.TaskState) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimPrefix(string(s), "TASK_STATE_")), "_", "-")
}

// partsText joins the text parts; data parts are written as JSON and files by name.
func partsText(parts []*a2a.Part) string {
	var out []string
	for _, p := range parts {
		if p == nil {
			continue
		}
		if t := p.Text(); t != "" {
			out = append(out, t)
			continue
		}
		if d := p.Data(); d != nil {
			if j, err := json.Marshal(d); err == nil {
				out = append(out, string(j))
			}
			continue
		}
		if p.Filename != "" {
			out = append(out, "[file "+p.Filename+"]")
		}
	}
	return strings.Join(out, "\n")
}

func textResult(r AgentReply) *mcp.CallToolResult {
	text := r.Text
	if r.Kind == "task" {
		meta := "task_id: " + r.TaskID + ", state: " + r.State
		if r.ContextID != "" {
			meta += ", context_id: " + r.ContextID
		}
		switch r.State {
		case "input-required":
			meta += "\nThe agent needs more input: call " + ToolSendMessage + " again with this task_id."
		case "submitted", "working":
			meta += "\nThe task is still running: call " + ToolGetTask + " with this task_id later."
		}
		if text == "" {
			text = meta
		} else {
			text += "\n\n" + meta
		}
	} else if r.ContextID != "" {
		text += "\n\ncontext_id: " + r.ContextID
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

func errorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

// instructions and sendDescription describe the agent to the model from its card.
func instructions(c *a2a.AgentCard) string {
	s := c.Name + " is an A2A agent published through the AI gateway."
	if d := sentence(c.Description); d != "" {
		s += " " + d
	}
	return s + " Talk to it with " + ToolSendMessage + "; pass context_id to keep a conversation going."
}

func sendDescription(c *a2a.AgentCard) string {
	var sb strings.Builder
	sb.WriteString("Sends a message to the agent " + c.Name + " and returns its reply.")
	if d := sentence(c.Description); d != "" {
		sb.WriteString(" " + d)
	}
	if len(c.Skills) > 0 {
		sb.WriteString("\n\nWhat it can do:")
		for _, sk := range c.Skills {
			sb.WriteString("\n- " + firstNonEmpty(sk.Name, sk.ID))
			if sk.Description != "" {
				sb.WriteString(": " + sk.Description)
			}
			if len(sk.Examples) > 0 {
				sb.WriteString(" (for example: " + strings.Join(quoteAll(sk.Examples), ", ") + ")")
			}
		}
	}
	sb.WriteString("\n\nTo continue a conversation, pass the context_id of the earlier reply; to answer a task waiting for input, pass its task_id.")
	return sb.String()
}

// sentence trims s and ends it with a period, so it reads well before more text.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s != "" && !strings.ContainsAny(s[len(s)-1:], ".!?") {
		s += "."
	}
	return s
}

func quoteAll(v []string) []string {
	out := make([]string, len(v))
	for i, s := range v {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

// bridgeTransport sends the facade's A2A calls to the agent as the proxy
// would: with the outbound credential, the caller's identity and the request's
// trace context, through the proxy's (SSRF-guarded) transport.
type bridgeTransport struct {
	p        *Proxy
	in       *http.Request
	consumer store.Consumer
	svc      store.Service
}

func (t *bridgeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Del("Authorization")
	req.Header.Del(APIKeyHeader)
	req.Header.Set(CallerHeader, t.consumer.Ref())
	for _, h := range []string{obs.TraceparentHeader, obs.RequestIDHeader} {
		if v := t.in.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	if cred, err := t.p.Store.GetOutboundCredential(req.Context(), t.svc.ID); err == nil {
		t.p.applyCredential(req, cred)
	}
	base := t.p.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

// peekMCP reads the MCP method and, for tools/call, the tool name, without
// consuming the body. 2026-07-28 clients also send them as headers.
func peekMCP(r *http.Request) (method, tool string) {
	method, tool = r.Header.Get("Mcp-Method"), r.Header.Get("Mcp-Name")
	if method != "" || r.Body == nil {
		return method, tool
	}
	buf, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(buf), r.Body))
	if err != nil {
		return "", ""
	}
	var msg struct {
		Method string `json:"method"`
		Params struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	if json.Unmarshal(buf, &msg) != nil {
		return "", ""
	}
	if msg.Method == "tools/call" {
		tool = msg.Params.Name
	}
	return msg.Method, tool
}
