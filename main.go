package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

//go:embed web/*
var assets embed.FS

func demo(scenario string, meter uint16) (map[string]any, error) {
	dir, err := os.MkdirTemp("", "segmentstore-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "trace.seg")
	initial, err := recoverFile(path)
	if err != nil {
		return nil, err
	}
	for _, item := range []record{{0, 2, 1, 21}, {0, 1, 2, 55}, {0, 6, 1, 27}, {0, 4, 1, -3}, {0, 7, 2, 65}} {
		if err = initial.append(item.minute, item.meter, item.reading); err != nil {
			_ = initial.file.Close()
			return nil, err
		}
	}
	if err = initial.file.Close(); err != nil {
		return nil, err
	}
	if scenario == "torn" || scenario == "damaged" {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return nil, err
		}
		raw := encode(record{6, 9, 1, 30})
		payload := raw[:7]
		if scenario == "damaged" {
			raw[5] ^= 1
			payload = raw[:]
		}
		_, writeErr := file.Write(payload)
		closeErr := file.Close()
		if writeErr != nil {
			return nil, writeErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	recovered, err := recoverFile(path)
	if err != nil {
		var corrupt *corruptRecord
		if errors.As(err, &corrupt) {
			return map[string]any{"summary": "Recovery refused to modify the file. A complete record failed integrity validation.",
				"metrics": [][]any{{"Recovery", "Blocked"}, {"Verified prefix bytes", corrupt.Offset}, {"Bytes discarded", 0}},
				"table":   map[string]any{"title": "Recovery outcome", "columns": []string{"Detail"}, "rows": [][]any{{err.Error()}}}}, nil
		}
		return nil, err
	}
	defer recovered.file.Close()
	if err = recovered.append(10, 1, 31); err != nil {
		return nil, err
	}
	rows := make([][]any, 0)
	points := make([]map[string]any, 0)
	for _, item := range recovered.query(meter, 0, 12) {
		rows = append(rows, []any{item.sequence, item.minute, item.meter, item.reading})
		points = append(points, map[string]any{"label": fmt.Sprintf("Minute %d", item.minute), "value": item.reading,
			"detail": fmt.Sprintf("Sequence %d · meter %d · reading %d", item.sequence, item.meter, item.reading)})
	}
	return map[string]any{
		"summary": "A valid segment reopened successfully and accepted a new synced record.",
		"metrics": [][]any{{"Verified on reopen", len(recovered.records) - 1}, {"Tail bytes discarded", recovered.tail}, {"Next record sequence", len(recovered.records)}},
		"chart":   map[string]any{"title": "Meter readings after reopen", "points": points},
		"table":   map[string]any{"title": "Recovered meter history", "columns": []string{"Sequence", "Minute", "Meter", "Reading"}, "rows": rows},
	}, nil
}

func api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	q := r.URL.Query()
	mode := q.Get("case")
	meter, err := strconv.Atoi(q.Get("meter"))
	if err != nil || meter < 1 || meter > 2 || (mode != "torn" && mode != "normal" && mode != "damaged") {
		w.WriteHeader(400)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Choose a recovery scenario and a meter between 1 and 2."})
		return
	}
	result, err := demo(mode, uint16(meter))
	if err != nil {
		log.Print(err)
		w.WriteHeader(500)
		result = map[string]any{"error": "The segment could not be replayed."}
	}
	_ = json.NewEncoder(w).Encode(result)
}

func main() {
	if len(os.Args) != 1 {
		if len(os.Args) != 3 || os.Args[1] != "inspect" {
			log.Fatal("Use inspect PATH to verify a segment, or run without arguments to serve the workbench.")
		}
		result, err := inspectSegment(os.Args[2])
		if err != nil {
			log.Fatal(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			log.Fatal(err)
		}
		if result.Status != "Clean" {
			os.Exit(2)
		}
		return
	}
	web, _ := fs.Sub(assets, "web")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/run", api)
	mux.Handle("GET /", http.FileServer(http.FS(web)))
	addr := os.Getenv("BIND_ADDRESS")
	if addr == "" {
		addr = "127.0.0.1:8099"
	}
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Serving http://%s", addr)
	log.Fatal(server.ListenAndServe())
}
