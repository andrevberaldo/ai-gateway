package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func seedForTest(t *testing.T) []seedTask {
	t.Helper()
	var seed []seedTask
	if err := json.Unmarshal(tasksJSON, &seed); err != nil {
		t.Fatal(err)
	}
	return seed
}

func ids(tasks []Task) string {
	var out []string
	for _, t := range tasks {
		out = append(out, t.ID)
	}
	return strings.Join(out, ",")
}

func TestSeed(t *testing.T) {
	seed := seedForTest(t)
	if len(seed) < 20 {
		t.Fatalf("expected at least 20 tasks, got %d", len(seed))
	}
	for _, s := range seed {
		if _, ok := roomLabels[s.Room]; !ok {
			t.Errorf("%s: unknown room %q", s.ID, s.Room)
		}
		if _, ok := statusLabels[s.Status]; !ok || s.Status == "todas" {
			t.Errorf("%s: unknown status %q", s.ID, s.Status)
		}
	}
}

func TestAnswer(t *testing.T) {
	seed := seedForTest(t)
	today := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		msg, want string
	}{
		{"O que está atrasado na cozinha?", "t02"},
		{"tarefas atrasadas", "t16,t02,t11,t05"},
		{"o que é para HOJE?", "t01,t08,t10,t14,t18"},
		{"o que é urgente da Bia?", "t02,t08,t14"},
		{"tarefas do Theo para amanhã", "t04,t12"},
		{"o que já foi feito?", "t13,t20,t07"},
		{"todas as tarefas do banheiro", "t13,t11,t12"},
		{"bathroom overdue", "t11"},
		{"lavanderia e cozinha", "t16,t14,t15"},
	}
	for _, c := range cases {
		_, res := answer(seed, today, c.msg)
		if res == nil {
			t.Fatalf("%q: no data", c.msg)
		}
		if got := ids(res.Tasks); got != c.want {
			t.Errorf("%q: got %s, want %s", c.msg, got, c.want)
		}
	}
}

func TestDefaultAndHelp(t *testing.T) {
	seed := seedForTest(t)
	today := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	text, res := answer(seed, today, "hello through the gateway")
	if res.Count != 18 || !strings.HasPrefix(text, "Encontrei 18 tarefas (status: em aberto; hoje é 09/12/2026).") {
		t.Errorf("default listing: %d tasks, text %q", res.Count, text)
	}
	if !strings.Contains(text, "Limpar a geladeira: cozinha, Bia, ATRASADA há 3 dias (venceu 06/12), pendente (mensal)") {
		t.Errorf("unexpected line format:\n%s", text)
	}
	if text, res := answer(seed, today, "ajuda"); res != nil || !strings.Contains(text, "agente de tarefas da casa") {
		t.Errorf("help: %q", text)
	}
}
