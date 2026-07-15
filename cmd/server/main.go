package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"

	"camelup/internal/room"
	"camelup/internal/ws"
)

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	r := room.NewRoom()
	http.HandleFunc("/ws", ws.Handler(r))

	slog.Info("Camel Up 服务端启动", "地址", *addr)
	if err := http.ListenAndServe(*addr, nil); err != nil {
		slog.Error("服务端退出", "错误", err)
		os.Exit(1)
	}
}
