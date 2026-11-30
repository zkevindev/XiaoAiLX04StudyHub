package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/xiaoailx04/studyhub/internal/api"
	"github.com/xiaoailx04/studyhub/internal/asr"
	"github.com/xiaoailx04/studyhub/internal/config"
	"github.com/xiaoailx04/studyhub/internal/llm"
	"github.com/xiaoailx04/studyhub/internal/music"
	"github.com/xiaoailx04/studyhub/internal/release"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/tts"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	if len(os.Args) == 2 && os.Args[1] == "supervise" && cfg.ReleasePublicKey != "" {
		binary, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		manager, err := release.Open(cfg.DataDir, cfg.ReleasePublicKey)
		if err != nil {
			log.Fatalf("open server release worker: %v", err)
		}
		ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer cancel()
		if err := manager.Run(ctx, release.Runtime{DataDir: cfg.DataDir, ImageBinary: binary, ImageWebDir: cfg.WebDir, ListenAddr: cfg.ListenAddr}); err != nil && ctx.Err() == nil {
			log.Fatalf("run server release worker: %v", err)
		}
		return
	}

	st, err := store.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("open sqlite store: %v", err)
	}
	defer st.Close()

	backupDir := filepath.Join(cfg.DataDir, "backups")
	if _, err := st.BackupDatabase(backupDir, time.Now(), 7); err != nil {
		log.Printf("initial sqlite backup: %v", err)
	}

	retentionCtx, stopRetention := context.WithCancel(context.Background())
	defer stopRetention()
	go func() {
		for {
			now := time.Now()
			midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
			timer := time.NewTimer(time.Until(midnight))
			select {
			case <-retentionCtx.Done():
				timer.Stop()
				return
			case <-timer.C:
				if err := st.PruneCompletionHistory(time.Now()); err != nil {
					log.Printf("prune task completion history: %v", err)
				}
				if _, err := st.BackupDatabase(backupDir, time.Now(), 7); err != nil {
					log.Printf("daily sqlite backup: %v", err)
				}
			}
		}
	}()

	ttsEngine, err := tts.NewEngine(filepath.Join(cfg.DataDir, "tts_cache"))
	if err != nil {
		log.Fatalf("init tts engine: %v", err)
	}
	if removed, err := ttsEngine.PruneCache(0); err != nil {
		log.Printf("initial tts cache prune: %v", err)
	} else if removed > 0 {
		log.Printf("pruned %d old tts cache files", removed)
	}

	musicLib, err := music.NewLibrary(cfg.MusicDir)
	if err != nil {
		log.Fatalf("init music library: %v", err)
	}

	srv := api.NewServer(cfg, st, llm.NewClient(), ttsEngine, asr.NewClient(), musicLib)
	setupPath, err := srv.PrepareAdminSetup()
	if err != nil {
		log.Fatalf("prepare admin setup: %v", err)
	}
	if setupPath != "" {
		log.Printf("Admin setup required. Read the one-time code on the server from %s", setupPath)
	}
	srv.StartReportScheduler(retentionCtx)
	srv.StartWebDAVBackupScheduler(retentionCtx)
	httpServer := &http.Server{
		Addr:         cfg.ListenAddr,
		Handler:      srv.Handler(),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Printf("LX04 StudyHub Go Server listening on %s", cfg.ListenAddr)
		log.Printf("Parent console: /admin/ (static files from %s)", cfg.WebDir)
		log.Printf("Data Dir: %s | Music Dir: %s", cfg.DataDir, cfg.MusicDir)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http listen: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Println("Shutting down gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
