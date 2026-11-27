package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/backup"
	"homelab-portal/internal/config"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

type BackupHandler struct {
	cfg   *config.Config
	mgr   *backup.Manager
	store *store.Store
}

func NewBackupHandler(cfg *config.Config, mgr *backup.Manager, st *store.Store) *BackupHandler {
	return &BackupHandler{cfg: cfg, mgr: mgr, store: st}
}

func (h *BackupHandler) Export(c *gin.Context) {
	var opts backup.ExportOptions
	if err := c.ShouldBindJSON(&opts); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误: " + err.Error()})
		return
	}

	ctx := c.Request.Context()
	env, raw, err := h.mgr.Export(ctx, opts)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	filename := fmt.Sprintf("homelab-backup-%s.json", time.Now().UTC().Format("20060102-150405"))
	actor := middleware.CurrentUser(c)
	h.store.RecordAudit(ctx, actor.ID, actor.Username, "backup.export", "backup", filename, middleware.RealClientIP(c), models.AuditSuccess, map[string]any{
		"encrypt_mode":        env.EncryptMode,
		"include_secrets":     env.Summary.IncludeSecrets,
		"include_users":       env.Summary.IncludeUsers,
		"include_certs_files": env.Summary.IncludeCertsFiles,
		"counts":              env.Summary.Counts,
		"note":                env.Note,
	})

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("X-Backup-Filename", filename)
	c.Data(http.StatusOK, "application/json; charset=utf-8", raw)
}

func (h *BackupHandler) Inspect(c *gin.Context) {
	var raw []byte
	var passphrase string

	if strings.HasPrefix(c.ContentType(), "multipart/form-data") {
		var err error
		raw, err = readUploadedBackupBytes(c)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		passphrase = c.PostForm("passphrase")
	} else {
		var req struct {
			Filename   string `json:"filename" binding:"required"`
			Passphrase string `json:"passphrase"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请上传备份文件或指定本地快照文件名"})
			return
		}
		var err error
		raw, err = h.mgr.ReadLocalSnapshot(req.Filename)
		if err != nil {
			writeLocalSnapshotErr(c, err)
			return
		}
		passphrase = req.Passphrase
	}

	res, err := h.mgr.Inspect(raw, passphrase)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *BackupHandler) Import(c *gin.Context) {
	raw, err := readUploadedBackupBytes(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var opts backup.RestoreOptions
	optsJSON := strings.TrimSpace(c.PostForm("options"))
	if optsJSON == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "缺少恢复选项 options 参数"})
		return
	}
	if err := json.Unmarshal([]byte(optsJSON), &opts); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "恢复选项 JSON 格式错误: " + err.Error()})
		return
	}

	ctx := c.Request.Context()
	actor := middleware.CurrentUser(c)
	sess := middleware.CurrentSession(c)
	res, err := h.mgr.Restore(ctx, raw, opts, actor, sess)
	if err != nil {
		h.store.RecordAudit(ctx, actor.ID, actor.Username, "backup.import", "backup", "upload", middleware.RealClientIP(c), models.AuditFailed, map[string]any{
			"mode":  opts.Mode,
			"error": err.Error(),
		})
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	h.store.RecordAudit(ctx, actor.ID, actor.Username, "backup.import", "backup", "upload", middleware.RealClientIP(c), models.AuditSuccess, map[string]any{
		"mode":                res.Mode,
		"pre_backup_filename": res.PreBackupFilename,
		"counts":              res.Counts,
		"cert_files_restored": res.CertFilesRestored,
		"acme_files_restored": res.ACMEFilesRestored,
		"nginx_applied":       res.NginxApplied,
		"reauth_required":     res.ReauthRequired,
	})
	c.JSON(http.StatusOK, res)
}

func (h *BackupHandler) ListLocal(c *gin.Context) {
	list, err := h.mgr.ListLocalSnapshots()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"backups":     list,
		"backups_dir": h.cfg.BackupsDir,
	})
}

func (h *BackupHandler) CreateLocal(c *gin.Context) {
	var opts backup.ExportOptions
	if err := c.ShouldBindJSON(&opts); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数格式错误: " + err.Error()})
		return
	}

	ctx := c.Request.Context()
	info, err := h.mgr.CreateLocalSnapshot(ctx, opts)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	actor := middleware.CurrentUser(c)
	h.store.RecordAudit(ctx, actor.ID, actor.Username, "backup.snapshot_create", "backup", info.Filename, middleware.RealClientIP(c), models.AuditSuccess, map[string]any{
		"encrypt_mode": info.EncryptMode,
		"size_bytes":   info.SizeBytes,
		"counts":       info.Summary.Counts,
		"note":         info.Note,
	})
	c.JSON(http.StatusOK, gin.H{"backup": info})
}

func (h *BackupHandler) DownloadLocal(c *gin.Context) {
	filename := c.Param("filename")
	raw, err := h.mgr.ReadLocalSnapshot(filename)
	if err != nil {
		writeLocalSnapshotErr(c, err)
		return
	}
	actor := middleware.CurrentUser(c)
	h.store.RecordAudit(c.Request.Context(), actor.ID, actor.Username, "backup.snapshot_download", "backup", filename, middleware.RealClientIP(c), models.AuditSuccess, nil)

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("X-Backup-Filename", filename)
	c.Data(http.StatusOK, "application/json; charset=utf-8", raw)
}

func (h *BackupHandler) RestoreLocal(c *gin.Context) {
	filename := c.Param("filename")
	raw, err := h.mgr.ReadLocalSnapshot(filename)
	if err != nil {
		writeLocalSnapshotErr(c, err)
		return
	}

	var opts backup.RestoreOptions
	if err := c.ShouldBindJSON(&opts); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "恢复选项格式错误: " + err.Error()})
		return
	}

	ctx := c.Request.Context()
	actor := middleware.CurrentUser(c)
	sess := middleware.CurrentSession(c)
	res, err := h.mgr.Restore(ctx, raw, opts, actor, sess)
	if err != nil {
		h.store.RecordAudit(ctx, actor.ID, actor.Username, "backup.snapshot_restore", "backup", filename, middleware.RealClientIP(c), models.AuditFailed, map[string]any{
			"mode":  opts.Mode,
			"error": err.Error(),
		})
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	h.store.RecordAudit(ctx, actor.ID, actor.Username, "backup.snapshot_restore", "backup", filename, middleware.RealClientIP(c), models.AuditSuccess, map[string]any{
		"mode":                res.Mode,
		"pre_backup_filename": res.PreBackupFilename,
		"counts":              res.Counts,
		"nginx_applied":       res.NginxApplied,
		"reauth_required":     res.ReauthRequired,
	})
	c.JSON(http.StatusOK, res)
}

func (h *BackupHandler) DeleteLocal(c *gin.Context) {
	filename := c.Param("filename")
	if err := h.mgr.DeleteLocalSnapshot(filename); err != nil {
		writeLocalSnapshotErr(c, err)
		return
	}
	actor := middleware.CurrentUser(c)
	h.store.RecordAudit(c.Request.Context(), actor.ID, actor.Username, "backup.snapshot_delete", "backup", filename, middleware.RealClientIP(c), models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func readUploadedBackupBytes(c *gin.Context) ([]byte, error) {
	fh, err := c.FormFile("file")
	if err != nil {
		return nil, errors.New("请选择需要导入的备份文件")
	}
	if fh.Size > backup.MaxBackupFileSize {
		return nil, fmt.Errorf("备份文件过大（最大支持 %d MiB）", backup.MaxBackupFileSize>>20)
	}
	f, err := fh.Open()
	if err != nil {
		return nil, fmt.Errorf("读取上传文件失败: %w", err)
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, backup.MaxBackupFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("读取备份文件内容失败: %w", err)
	}
	if len(raw) > backup.MaxBackupFileSize {
		return nil, fmt.Errorf("备份文件过大（最大支持 %d MiB）", backup.MaxBackupFileSize>>20)
	}
	return raw, nil
}

func writeLocalSnapshotErr(c *gin.Context, err error) {
	if errors.Is(err, os.ErrNotExist) {
		c.JSON(http.StatusNotFound, gin.H{"error": "指定的备份快照不存在"})
		return
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
}
