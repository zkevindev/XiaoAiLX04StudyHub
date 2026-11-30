package api

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xiaoailx04/studyhub/internal/store"
	"github.com/xiaoailx04/studyhub/internal/webdav"
)

type webDAVBackup struct {
	LastAttempt time.Time `json:"last_attempt,omitzero"`
	LastSuccess time.Time `json:"last_success,omitzero"`
	File        string    `json:"file,omitempty"`
	Error       string    `json:"error,omitempty"`
}

var (
	errWebDAVBackupBusy = errors.New("已有一个 WebDAV 备份正在运行")
	errWebDAVBackupOff  = errors.New("请先启用 WebDAV 并保存备份目录")
)

func (s *Server) handleStartWebDAVBackup(w http.ResponseWriter, r *http.Request) {
	if !decodeWebDAVJSON(w, r, &struct{}{}) {
		return
	}
	err := s.startWebDAVBackup(context.WithoutCancel(r.Context()), time.Now(), false)
	switch {
	case errors.Is(err, errWebDAVBackupBusy), errors.Is(err, errWebDAVBackupOff):
		writeError(w, 409, err.Error())
	case err != nil:
		writeError(w, 500, "无法启动 WebDAV 备份")
	default:
		writeJSON(w, http.StatusAccepted, map[string]bool{"backup_running": true})
	}
}

func (s *Server) StartWebDAVBackupScheduler(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			now := time.Now()
			if s.adminPasswordConfigured() {
				if err := s.startWebDAVBackup(ctx, now, true); err != nil &&
					!errors.Is(err, errWebDAVBackupBusy) && !errors.Is(err, errWebDAVBackupOff) {
					log.Printf("start scheduled WebDAV backup: %v", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (s *Server) startWebDAVBackup(ctx context.Context, now time.Time, scheduled bool) error {
	s.webDAVMu.Lock()
	defer s.webDAVMu.Unlock()
	if s.webDAVRunning {
		return errWebDAVBackupBusy
	}
	state, err := s.readWebDAVState()
	if err != nil {
		return err
	}
	if !state.Enabled || state.BackupDir == "" {
		return errWebDAVBackupOff
	}
	if scheduled {
		today := now.Format(time.DateOnly)
		if !state.DailyBackup || state.Backup.LastSuccess.In(now.Location()).Format(time.DateOnly) == today ||
			now.Sub(state.Backup.LastAttempt) < 15*time.Minute {
			return nil
		}
	}
	client, err := webdav.New(state.URL, state.Username, state.Password)
	if err != nil {
		return err
	}
	s.webDAVRunning = true
	go s.runWebDAVBackup(ctx, client, state, now)
	return nil
}

func (s *Server) runWebDAVBackup(ctx context.Context, client *webdav.Client, state webDAVState, now time.Time) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	name := fmt.Sprintf("studyhub-%s-%s.zip", now.UTC().Format("20060102T150405Z"), uuid.NewString())
	err := s.uploadWebDAVBackup(ctx, client, path.Join(state.BackupDir, name), now)

	s.webDAVMu.Lock()
	defer s.webDAVMu.Unlock()
	state.Backup.LastAttempt = time.Now()
	if err != nil {
		state.Backup.Error = err.Error()
		log.Printf("WebDAV backup: %v", err)
	} else {
		state.Backup.LastSuccess = state.Backup.LastAttempt
		state.Backup.File = name
		state.Backup.Error = ""
	}
	if err := s.writeWebDAVState(state); err != nil {
		log.Printf("save WebDAV backup status: %v", err)
	}
	s.webDAVRunning = false
}

func (s *Server) uploadWebDAVBackup(ctx context.Context, client *webdav.Client, destination string, now time.Time) error {
	workDir, err := os.MkdirTemp(s.cfg.DataDir, ".webdav-backup-*")
	if err != nil {
		return errors.New("无法创建备份工作目录")
	}
	defer os.RemoveAll(workDir)
	database, err := s.store.BackupDatabase(workDir, now, 1)
	if err != nil {
		log.Printf("create WebDAV backup database snapshot: %v", err)
		return errors.New("无法生成数据库快照")
	}
	pdfs, err := store.BackupTextbookFiles(ctx, database)
	if err != nil {
		log.Printf("read WebDAV backup textbook list: %v", err)
		return errors.New("无法读取快照中的教材索引")
	}
	archive, err := os.CreateTemp(workDir, "archive-*.zip")
	if err != nil {
		return errors.New("无法创建备份压缩包")
	}
	defer archive.Close()
	writer := zip.NewWriter(archive)
	if err = addWebDAVBackupFile(writer, "studyhub.db", database); err != nil {
		return errors.New("无法将数据库写入备份压缩包")
	}
	for _, name := range pdfs {
		if err := ctx.Err(); err != nil {
			return errors.New("备份已取消或超时")
		}
		if !webdav.ValidPath(name) || name == "" || strings.Contains(name, "/") {
			return errors.New("数据库中的教材文件名不正确")
		}
		if err := addWebDAVBackupFile(writer, "textbooks/"+name, filepath.Join(s.cfg.DataDir, "textbooks", name)); err != nil {
			log.Printf("add textbook to WebDAV backup: %v", err)
			return errors.New("无法备份教材 PDF，请检查教材文件是否完整")
		}
	}
	if err := writer.Close(); err != nil {
		return errors.New("无法完成备份压缩包")
	}
	size, err := archive.Seek(0, io.SeekCurrent)
	if err != nil {
		return errors.New("无法读取备份大小")
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return errors.New("无法读取备份压缩包")
	}
	return client.UploadBackup(ctx, destination, archive, size)
}

func addWebDAVBackupFile(writer *zip.Writer, name, source string) error {
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	entry, err := writer.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(entry, file)
	return err
}
