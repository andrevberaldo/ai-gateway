// house-tasks is a mock A2A v1.0 agent (a2a-go, no LLM) that answers questions
// about household chores from a fixed list. It reads keywords in the message
// ("atrasadas", "cozinha", "Bia", "hoje") and replies with a text summary and a
// data part with the matching tasks as JSON, so its answers are predictable in tests.
//
// Due dates are stored as days from today, so "overdue" and "today" always have
// answers. TODAY=YYYY-MM-DD pins the date; TZ (default America/Sao_Paulo) sets the zone.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"iter"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // the distroless image has no zoneinfo

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
)

//go:embed tasks.json
var tasksJSON []byte

// seedTask is a task as stored in tasks.json.
type seedTask struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Room       string `json:"room"`
	Assignee   string `json:"assignee"`
	DueInDays  int    `json:"due_in_days"`
	Recurrence string `json:"recurrence"` // diaria, semanal, quinzenal, mensal, nenhuma
	Status     string `json:"status"`     // pendente, em_andamento, concluida
}

// Task is a task as returned to the caller, with its due date resolved.
type Task struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Room       string `json:"room"`
	Assignee   string `json:"assignee"`
	DueDate    string `json:"due_date"`
	Recurrence string `json:"recurrence"`
	Status     string `json:"status"`
	Overdue    bool   `json:"overdue"`
	dueIn      int
}

// Query is what the agent understood from the message.
type Query struct {
	Room     string `json:"room,omitempty"`
	Assignee string `json:"assignee,omitempty"`
	When     string `json:"when,omitempty"`   // overdue, today, tomorrow, week, urgent
	Status   string `json:"status,omitempty"` // pendente, em_andamento, concluida, todas
	Help     bool   `json:"-"`
}

// Result is the data part of the reply.
type Result struct {
	Today string `json:"today"`
	Query Query  `json:"query"`
	Count int    `json:"count"`
	Tasks []Task `json:"tasks"`
}

var roomLabels = map[string]string{
	"cozinha": "cozinha", "sala": "sala", "quarto": "quarto", "banheiro": "banheiro",
	"lavanderia": "lavanderia", "quintal": "quintal", "escritorio": "escritório", "garagem": "garagem",
}

// roomWords maps words in a message (already without accents) to a room.
var roomWords = map[string]string{
	"cozinha": "cozinha", "kitchen": "cozinha",
	"sala": "sala", "living room": "sala",
	"quarto": "quarto", "quartos": "quarto", "bedroom": "quarto",
	"banheiro": "banheiro", "banheiros": "banheiro", "bathroom": "banheiro",
	"lavanderia": "lavanderia", "area de servico": "lavanderia", "laundry": "lavanderia",
	"quintal": "quintal", "jardim": "quintal", "yard": "quintal", "garden": "quintal",
	"escritorio": "escritorio", "office": "escritorio",
	"garagem": "garagem", "garage": "garagem",
}

func main() {
	addr := env("ADDR", ":9004")
	publicURL := strings.TrimRight(env("PUBLIC_URL", "http://localhost:9004"), "/")
	var seed []seedTask
	if err := json.Unmarshal(tasksJSON, &seed); err != nil {
		log.Fatal(err)
	}
	loc, err := time.LoadLocation(env("TZ", "America/Sao_Paulo"))
	if err != nil {
		log.Fatal(err)
	}
	today := func() time.Time {
		if d, err := time.ParseInLocation("2006-01-02", os.Getenv("TODAY"), loc); err == nil {
			return d
		}
		y, m, d := time.Now().In(loc).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, loc)
	}

	executor := a2asrv.AgentExecutorFunc(func(ctx context.Context, ec *a2asrv.ExecutorContext) iter.Seq2[a2a.Event, error] {
		return func(yield func(a2a.Event, error) bool) {
			var text []string
			if ec.Message != nil {
				for _, p := range ec.Message.Parts {
					if t := p.Text(); t != "" {
						text = append(text, t)
					}
				}
			}
			reply, data := answer(seed, today(), strings.Join(text, " "))
			parts := []*a2a.Part{a2a.NewTextPart(reply)}
			if data != nil {
				parts = append(parts, a2a.NewDataPart(data))
			}
			yield(a2a.NewMessage(a2a.MessageRoleAgent, parts...), nil)
		}
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(a2asrv.NewHandler(executor)))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(agentCard(publicURL)))
	log.Printf("house-tasks on %s (card at %s%s)", addr, publicURL, a2asrv.WellKnownAgentCardPath)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func agentCard(publicURL string) *a2a.AgentCard {
	return &a2a.AgentCard{
		Name: "Tarefas da Casa",
		Description: "Consulta as tarefas domésticas da casa (dados de exemplo): por cômodo, por responsável " +
			"(Andre, Bia, Theo), por prazo e por status. Responde em texto e com um JSON das tarefas encontradas",
		Version: "0.1.0",
		SupportedInterfaces: []*a2a.AgentInterface{
			a2a.NewAgentInterface(publicURL+"/invoke", a2a.TransportProtocolJSONRPC),
		},
		DefaultInputModes:  []string{"text/plain"},
		DefaultOutputModes: []string{"text/plain", "application/json"},
		Capabilities:       a2a.AgentCapabilities{Streaming: true},
		Skills: []a2a.AgentSkill{
			{
				ID: "listar_tarefas", Name: "Listar tarefas",
				Description: "Lista as tarefas em aberto; com \"todas\" inclui as concluídas, com \"concluídas\" mostra só essas",
				Tags:        []string{"casa", "tarefas"}, Examples: []string{"quais são as tarefas?", "mostre todas as tarefas", "o que já foi feito?"},
			},
			{
				ID: "filtrar_por_comodo", Name: "Filtrar por cômodo",
				Description: "Cômodos: cozinha, sala, quarto, banheiro, lavanderia, quintal, escritório, garagem",
				Tags:        []string{"casa", "filtro"}, Examples: []string{"tarefas da cozinha", "o que falta no banheiro?"},
			},
			{
				ID: "filtrar_por_responsavel", Name: "Filtrar por responsável",
				Description: "Tarefas de uma pessoa da casa: Andre, Bia ou Theo",
				Tags:        []string{"casa", "filtro"}, Examples: []string{"tarefas do Theo", "o que a Bia tem para fazer?"},
			},
			{
				ID: "filtrar_por_prazo", Name: "Filtrar por prazo",
				Description: "Prazo: hoje, amanhã ou próximos 7 dias (\"semana\")",
				Tags:        []string{"casa", "prazo"}, Examples: []string{"o que vence amanhã?", "tarefas da semana"},
			},
			{
				ID: "atrasadas_e_hoje", Name: "Atrasadas e para hoje",
				Description: "O que está atrasado, o que vence hoje, ou os dois juntos (\"urgente\")",
				Tags:        []string{"casa", "prazo"}, Examples: []string{"o que está atrasado?", "o que é para hoje?", "o que é urgente?"},
			},
		},
	}
}

// answer builds the reply text and its data part for a message.
func answer(seed []seedTask, today time.Time, msg string) (string, *Result) {
	q := parse(msg, seed)
	if q.Help {
		return helpText, nil
	}
	tasks := filter(resolve(seed, today), q)
	res := &Result{Today: today.Format("2006-01-02"), Query: q, Count: len(tasks), Tasks: tasks}
	return render(tasks, q, today), res
}

const helpText = `Sou o agente de tarefas da casa. Posso responder, por exemplo:
- "quais são as tarefas?" (em aberto), "todas as tarefas", "o que já foi feito?"
- por cômodo: cozinha, sala, quarto, banheiro, lavanderia, quintal, escritório, garagem
- por responsável: Andre, Bia, Theo
- por prazo: "atrasadas", "hoje", "amanhã", "semana", "urgente" (atrasadas + hoje)
Dá para combinar: "tarefas atrasadas da Bia na cozinha".`

func resolve(seed []seedTask, today time.Time) []Task {
	out := make([]Task, 0, len(seed))
	for _, s := range seed {
		out = append(out, Task{
			ID: s.ID, Title: s.Title, Room: s.Room, Assignee: s.Assignee, Recurrence: s.Recurrence, Status: s.Status,
			DueDate: today.AddDate(0, 0, s.DueInDays).Format("2006-01-02"),
			Overdue: s.DueInDays < 0 && s.Status != "concluida",
			dueIn:   s.DueInDays,
		})
	}
	return out
}

// parse reads the keywords of a message. Words it does not know are ignored.
func parse(msg string, seed []seedTask) Query {
	s := " " + strings.Join(strings.FieldsFunc(fold(msg), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}), " ") + " "
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(s, " "+w+" ") {
				return true
			}
		}
		return false
	}
	prefix := func(stems ...string) bool {
		for _, st := range stems {
			if strings.Contains(s, " "+st) {
				return true
			}
		}
		return false
	}

	var q Query
	if has("ajuda", "help", "comandos") || strings.Contains(s, " o que voce faz ") || strings.Contains(s, " o que voce sabe ") {
		q.Help = true
		return q
	}
	first := len(s)
	for w, room := range roomWords { // the room named first wins
		if i := strings.Index(s, " "+w+" "); i >= 0 && i < first {
			first, q.Room = i, room
		}
	}
	for _, t := range seed {
		if has(fold(t.Assignee)) {
			q.Assignee = t.Assignee
			break
		}
	}
	overdue := prefix("atrasad", "vencid", "overdue") || has("atraso", "late")
	todayW := has("hoje", "today")
	switch {
	case prefix("urgent") || overdue && todayW:
		q.When = "urgent"
	case overdue:
		q.When = "overdue"
	case todayW:
		q.When = "today"
	case has("amanha", "tomorrow"):
		q.When = "tomorrow"
	case prefix("semana", "week") || has("7 dias", "proximos dias"):
		q.When = "week"
	}
	switch {
	case has("todas", "tudo", "all"):
		q.Status = "todas"
	case prefix("concluid", "finalizad", "complet") || has("feita", "feitas", "feito", "done"):
		q.Status = "concluida"
	case prefix("andamento", "progress", "comecad"):
		q.Status = "em_andamento"
	}
	return q
}

func filter(tasks []Task, q Query) []Task {
	out := []Task{}
	for _, t := range tasks {
		switch q.Status {
		case "", "pendente":
			if t.Status == "concluida" {
				continue
			}
		case "todas":
		default:
			if t.Status != q.Status {
				continue
			}
		}
		if q.Room != "" && t.Room != q.Room || q.Assignee != "" && t.Assignee != q.Assignee {
			continue
		}
		switch q.When {
		case "overdue":
			if t.dueIn >= 0 {
				continue
			}
		case "today":
			if t.dueIn != 0 {
				continue
			}
		case "urgent":
			if t.dueIn > 0 {
				continue
			}
		case "tomorrow":
			if t.dueIn != 1 {
				continue
			}
		case "week":
			if t.dueIn < 0 || t.dueIn > 7 {
				continue
			}
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].dueIn < out[j].dueIn })
	return out
}

var whenLabels = map[string]string{
	"overdue": "atrasadas", "today": "para hoje", "tomorrow": "para amanhã",
	"week": "nos próximos 7 dias", "urgent": "atrasadas ou para hoje",
}

var statusLabels = map[string]string{
	"pendente": "pendente", "em_andamento": "em andamento", "concluida": "concluída", "todas": "todas",
}

func render(tasks []Task, q Query, today time.Time) string {
	var filters []string
	if q.Room != "" {
		filters = append(filters, "cômodo: "+roomLabels[q.Room])
	}
	if q.Assignee != "" {
		filters = append(filters, "responsável: "+q.Assignee)
	}
	if q.When != "" {
		filters = append(filters, "prazo: "+whenLabels[q.When])
	}
	if q.Status != "" {
		filters = append(filters, "status: "+statusLabels[q.Status])
	} else {
		filters = append(filters, "status: em aberto")
	}

	var sb strings.Builder
	switch len(tasks) {
	case 0:
		sb.WriteString("Nenhuma tarefa encontrada")
	case 1:
		sb.WriteString("Encontrei 1 tarefa")
	default:
		fmt.Fprintf(&sb, "Encontrei %d tarefas", len(tasks))
	}
	fmt.Fprintf(&sb, " (%s; hoje é %s).", strings.Join(filters, ", "), today.Format("02/01/2006"))
	for _, t := range tasks {
		fmt.Fprintf(&sb, "\n- %s: %s, %s, %s, %s (%s)", t.Title, roomLabels[t.Room], t.Assignee, dueText(t), statusLabels[t.Status], t.Recurrence)
	}
	return sb.String()
}

func dueText(t Task) string {
	d, _ := time.Parse("2006-01-02", t.DueDate)
	date := d.Format("02/01")
	switch {
	case t.Overdue && t.dueIn == -1:
		return "ATRASADA há 1 dia (venceu " + date + ")"
	case t.Overdue:
		return fmt.Sprintf("ATRASADA há %d dias (venceu %s)", -t.dueIn, date)
	case t.dueIn == 0:
		return "vence hoje"
	case t.dueIn == 1:
		return "vence amanhã"
	default:
		return "vence " + date
	}
}

// fold lowercases s and removes Portuguese accents.
func fold(s string) string {
	return accents.Replace(strings.ToLower(s))
}

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i",
	"ó", "o", "ô", "o", "õ", "o", "ú", "u", "ü", "u", "ç", "c",
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
