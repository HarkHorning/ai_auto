package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

type TriageRequest struct {
	Service     string `json:"service"`
	Environment string `json:"environment"`
	EventCode   string `json:"event_code"`
	Message     string `json:"message"`
}

type TriageResponse struct {
	SuspectedCause string   `json:"suspected_cause"`
	FirstChecks    []string `json:"first_checks"`
	Confidence     string   `json:"confidence"`
	Citations      []string `json:"citations"`
	NeedsHuman     bool     `json:"needs_human_review"`
}

type DocChunk struct {
	Source  string
	Content string
	Tokens  map[string]int
}

type OllamaRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
	Format string `json:"format"`
}

type OllamaResponse struct {
	Response string `json:"response"`
}

func tokenize(s string) map[string]int {
	counts := make(map[string]int)
	var b strings.Builder
	flush := func() {
		if b.Len() >= 2 {
			counts[strings.ToLower(b.String())]++
		}
		b.Reset()
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return counts
}

func loadChunks(dir string) ([]DocChunk, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var chunks []DocChunk
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		parts := strings.Split(string(raw), "\n## ")
		for i, p := range parts {
			text := strings.TrimSpace(p)
			if i > 0 {
				text = "## " + text
			}
			if text == "" {
				continue
			}
			chunks = append(chunks, DocChunk{
				Source:  e.Name(),
				Content: text,
				Tokens:  tokenize(text),
			})
		}
	}
	return chunks, nil
}

func topChunks(chunks []DocChunk, query string, k int) []DocChunk {
	qTokens := tokenize(query)
	type scored struct {
		chunk DocChunk
		score int
	}
	var ranked []scored
	for _, c := range chunks {
		score := 0
		for tok, qCount := range qTokens {
			if dCount, ok := c.Tokens[tok]; ok {
				if dCount < qCount {
					score += dCount
				} else {
					score += qCount
				}
			}
		}
		if score > 0 {
			ranked = append(ranked, scored{chunk: c, score: score})
		}
	}
	sort.Slice(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	if len(ranked) > k {
		ranked = ranked[:k]
	}
	out := make([]DocChunk, 0, len(ranked))
	for _, r := range ranked {
		out = append(out, r.chunk)
	}
	return out
}

func main() {
	ollamaURL := envOr("OLLAMA_URL", "http://127.0.0.1:11434")
	model := envOr("MODEL_NAME", "qwen2.5:3b")
	dataDir := envOr("DATA_DIR", "./data")
	addr := envOr("LISTEN_ADDR", ":8080")

	client := &http.Client{Timeout: 90 * time.Second}

	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	http.HandleFunc("/triage", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req TriageRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}

		chunks, err := loadChunks(dataDir)
		if err != nil {
			http.Error(w, fmt.Sprintf("load chunks: %v", err), http.StatusInternalServerError)
			return
		}

		query := strings.Join([]string{req.Service, req.Environment, req.EventCode, req.Message}, " ")
		matches := topChunks(chunks, query, 2)

		var citations []string
		var ctxBuilder strings.Builder
		seen := map[string]bool{}
		for _, m := range matches {
			if !seen[m.Source] {
				citations = append(citations, m.Source)
				seen[m.Source] = true
			}
			ctxBuilder.WriteString("--- SOURCE: " + m.Source + " ---\n" + m.Content + "\n\n")
		}

		if len(matches) == 0 {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(TriageResponse{
				SuspectedCause:   "Insufficient matching runbook context",
				FirstChecks:      []string{"Verify raw telemetry payload", "Check recent deployment log", "Escalate to on-call SRE"},
				Confidence:       "low",
				Citations:        []string{},
				NeedsHuman: true,
			})
			return
		}

		prompt := fmt.Sprintf(`You are an SRE triage assistant. Use ONLY the provided runbook context. Do not invent commands or facts.
Return JSON matching this exact shape:
{"suspected_cause":"string","first_checks":["string"],"confidence":"low|medium|high","citations":["filename.md"],"needs_human_review":true}

TEVENT:
service=%s env=%s code=%s message=%s

RUNBOOK CONTEXT:
%s`, req.Service, req.Environment, req.EventCode, req.Message, ctxBuilder.String())

		payload, _ := json.Marshal(OllamaRequest{
			Model:  model,
			Prompt: prompt,
			Stream: false,
			Format: "json",
		})

		resp, err := client.Post(strings.TrimRight(ollamaURL, "/")+"/api/generate", "application/json", bytes.NewReader(payload))
		if err != nil {
			http.Error(w, fmt.Sprintf("ollama request failed: %v", err), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			http.Error(w, "read ollama response failed", http.StatusBadGateway)
			return
		}

		var oResp OllamaResponse
		if err := json.Unmarshal(body, &oResp); err != nil {
			http.Error(w, "decode ollama envelope failed", http.StatusBadGateway)
			return
		}

		var parsed TriageResponse
		if err := json.Unmarshal([]byte(oResp.Response), &parsed); err != nil {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(oResp.Response))
			return
		}
		if len(parsed.Citations) == 0 {
			parsed.Citations = citations
		}
		parsed.NeedsHuman = true

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(parsed)
	})

	log.Printf("listening on %s (ollama=%s model=%s)", addr, ollamaURL, model)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
