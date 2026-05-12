package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"retrafull/internal/agent"
	"retrafull/internal/compression"
	"retrafull/internal/config"
	ctxbuilder "retrafull/internal/context"
	"retrafull/internal/conversation"
	"retrafull/internal/core"
	"retrafull/internal/knowledge"
	"retrafull/internal/llm/nim"
	sqlitemem "retrafull/internal/memory/sqlite"
	"retrafull/internal/prompt"
	"retrafull/internal/ranking"
	"retrafull/internal/research"
	"retrafull/internal/search"
	spolicy "retrafull/internal/search/policy"
	qclass "retrafull/internal/search/query"
	"retrafull/internal/search/retrievers"
	"retrafull/internal/tools"
	"retrafull/pkg/logx"
)

func main() {
	cfgPath := flag.String("config", "", "Path to JSON config file")
	session := flag.String("session", "", "Session ID")
	stream := flag.Bool("stream", true, "Enable token streaming")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	if *session == "" {
		*session = cfg.App.DefaultSession
	}

	logger := logx.New(logx.Config{Level: cfg.Log.Level, JSON: cfg.Log.JSON})

	memStore, err := sqlitemem.New(cfg.Memory.SQLitePath)
	if err != nil {
		logger.Error("memory init failed", "error", err)
		os.Exit(1)
	}
	defer memStore.Close()

	ddg := search.NewDuckDuckGo(cfg.Search)
	knowledgeCache, err := knowledge.NewSQLiteCache(cfg.Memory.SQLitePath)
	if err != nil {
		logger.Error("knowledge cache init failed", "error", err)
		os.Exit(1)
	}
	defer knowledgeCache.Close()

	orchestrator := search.NewSearchOrchestrator(
		[]search.Retriever{
			retrievers.NewDuckDuckGoRetriever(ddg, cfg.Search.MaxResults+3),
			retrievers.NewRedditRetriever(5),
			retrievers.NewHackerNewsRetriever(5),
			retrievers.NewWikipediaRetriever(5),
			retrievers.NewArxivRetriever(5),
			retrievers.NewGitHubRetriever(5),
		},
		ranking.NewEngine(),
		knowledgeCache,
		qclass.NewClassifier(),
		spolicy.NewEngine(),
		research.NewLoop(),
		time.Duration(cfg.Search.TimeoutSec)*time.Second,
	)
	compressor := compression.NewCompressor(8)

	toolEngine := tools.NewEngine()
	toolEngine.Register(tools.NewMemoryRecallTool(memStore, cfg.Memory.MaxRecall))
	toolEngine.Register(tools.NewWeatherNowTool())
	toolEngine.Register(tools.NewDuckTool(ddg, cfg.Search.MaxResults))
	toolEngine.Register(tools.NewRetrievalTool(orchestrator, compressor))

	runtime := agent.NewRuntime(
		agent.NewDeterministicPlanner(),
		toolEngine,
		memStore,
		ctxbuilder.NewBuilder(prompt.NewManager()),
		nim.New(cfg.NIM),
		logger,
		cfg.Memory.MaxRecall,
		conversation.NewManager(45*time.Minute),
	)

	baseCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	input := strings.TrimSpace(strings.Join(flag.Args(), " "))
	if input != "" {
		runOnce(baseCtx, runtime, cfg, *session, input, *stream)
		return
	}

	repl(baseCtx, runtime, cfg, *session, *stream)
}

func repl(ctx context.Context, runtime *agent.Runtime, cfg config.Config, session string, stream bool) {
	s := bufio.NewScanner(os.Stdin)
	fmt.Println("Retra full ready. type 'exit' to quit")
	for {
		fmt.Print("> ")
		if !s.Scan() {
			return
		}
		line := strings.TrimSpace(s.Text())
		if line == "" {
			continue
		}
		if line == "exit" || line == "quit" || line == "q" {
			return
		}
		runOnce(ctx, runtime, cfg, session, line, stream)
	}
}

func runOnce(parent context.Context, runtime *agent.Runtime, cfg config.Config, session, input string, stream bool) {
	ctx, cancel := context.WithTimeout(parent, time.Duration(cfg.App.RequestTimeout)*time.Second)
	defer cancel()

	req := core.AgentRequest{UserInput: input, SessionID: session}
	resp, err := runtime.Run(ctx, req, stream, func(tok string) {
		fmt.Print(tok)
	})
	if stream {
		fmt.Println()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime error: %v\n", err)
		return
	}
	if !stream {
		fmt.Println(resp.Answer)
	}
	errSummary := agent.FormatToolErrors(resp.ToolCalls)
	if errSummary != "" {
		fmt.Fprintf(os.Stderr, "tool warnings: %s\n", errSummary)
	}
	fmt.Fprintf(os.Stderr, "done in %dms\n", resp.DurationMS)
}
