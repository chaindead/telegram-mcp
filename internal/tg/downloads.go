package tg

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/downloader"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

const (
	// Telegram's largest part size: fewer requests per file.
	downloadPartSize = 1 << 20
	// Assumed speed before any download was measured.
	assumedBytesPerSecond = 1 << 20
	maxRunningDownloads   = 2
	downloadTimeout       = time.Hour
	// A confirmed download that finishes within this time is answered directly.
	downloadWaitInline = 3 * time.Second
)

func newDownloader() *downloader.Downloader {
	return downloader.NewDownloader().WithPartSize(downloadPartSize)
}

func fileExt(f *mediaFile) string {
	if ext := filepath.Ext(f.name); ext != "" && len(ext) <= 10 {
		return strings.ToLower(ext)
	}
	if f.mime == "image/jpeg" {
		return ".jpg"
	}
	if exts, _ := mime.ExtensionsByType(f.mime); len(exts) > 0 {
		return exts[0]
	}
	return ".bin"
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func humanDuration(sec int) string {
	if sec < 60 {
		return fmt.Sprintf("about %d s", max(sec, 1))
	}
	return fmt.Sprintf("about %d min %d s", sec/60, sec%60)
}

// downloadJob is one background download.
type downloadJob struct {
	ID        string
	Chat      string
	MessageID int
	Path      string
	Total     int64
	Started   time.Time

	done   atomic.Int64
	cancel context.CancelFunc

	mu       sync.Mutex
	state    string // running, done, failed, cancelled
	err      string
	finished time.Time
	result   *DownloadResult
}

type downloadJobs struct {
	mu    sync.Mutex
	jobs  map[string]*downloadJob
	speed float64 // bytes per second of the last finished download, 0 = unknown
}

func (d *downloadJobs) running() int {
	n := 0
	for _, j := range d.jobs {
		j.mu.Lock()
		if j.state == "running" {
			n++
		}
		j.mu.Unlock()
	}
	return n
}

// estimate returns the expected seconds for n bytes and what the estimate is based on.
func (d *downloadJobs) estimate(n int64) (int, string) {
	d.mu.Lock()
	speed := d.speed
	d.mu.Unlock()
	basis := "speed measured on your last download"
	if speed <= 0 {
		speed, basis = assumedBytesPerSecond, "assumed 1 MB/s (no download measured yet)"
	}
	return int(math.Ceil(float64(n) / speed)), basis
}

// progressWriter counts bytes, hashes them and enforces the size cap.
type progressWriter struct {
	w    io.Writer
	h    hash.Hash
	job  *downloadJob
	max  int64
	size int64
}

func (pw *progressWriter) Write(p []byte) (int, error) {
	if pw.size+int64(len(p)) > pw.max {
		return 0, errTooLarge
	}
	n, err := pw.w.Write(p)
	pw.h.Write(p[:n])
	pw.size += int64(n)
	pw.job.done.Store(pw.size)
	return n, err
}

// ---- tg_download_media ----

// nolint:lll
type DownloadMediaArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id or me"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Message with a photo or file"`
	File      string `json:"file,omitempty" jsonschema:"description=File name inside the download folder (default telegram_<chat>_<message><ext>)"`
	Confirm   bool   `json:"confirm,omitempty" jsonschema:"description=Start the download. Without it only the size and estimated time are returned: show them to the user and set confirm=true once they agree"`
}

type DownloadPreview struct {
	Status           string `json:"status"`
	FileName         string `json:"file_name"`
	Size             int64  `json:"size"`
	SizeHuman        string `json:"size_human"`
	EstimatedSeconds int    `json:"estimated_seconds"`
	Estimate         string `json:"estimate"`
	EstimateBasis    string `json:"estimate_basis"`
	SaveAs           string `json:"save_as"`
	Next             string `json:"next"`
}

type DownloadResult struct {
	File         string  `json:"file"`
	Size         int64   `json:"size"`
	SHA256       string  `json:"sha256"`
	MimeType     string  `json:"mime_type,omitempty"`
	OriginalName string  `json:"original_file_name,omitempty"`
	Seconds      float64 `json:"seconds"`
}

type DownloadStatus struct {
	JobID       string          `json:"job_id"`
	Status      string          `json:"status"`
	Chat        string          `json:"chat"`
	MessageID   int             `json:"message_id"`
	File        string          `json:"file"`
	Size        int64           `json:"size"`
	Downloaded  int64           `json:"downloaded"`
	Percent     float64         `json:"percent"`
	SpeedPerSec string          `json:"speed,omitempty"`
	ETASeconds  *int            `json:"eta_seconds,omitempty"`
	Error       string          `json:"error,omitempty"`
	Result      *DownloadResult `json:"result,omitempty"`
}

func (j *downloadJob) status() DownloadStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	done := j.done.Load()
	s := DownloadStatus{JobID: j.ID, Status: j.state, Chat: j.Chat, MessageID: j.MessageID, File: j.Path,
		Size: j.Total, Downloaded: done, Error: j.err, Result: j.result}
	if j.Total > 0 {
		s.Percent = math.Round(float64(done)/float64(j.Total)*1000) / 10
	}
	end := time.Now()
	if !j.finished.IsZero() {
		end = j.finished
	}
	if el := end.Sub(j.Started).Seconds(); el > 0.5 && done > 0 {
		speed := float64(done) / el
		s.SpeedPerSec = humanSize(int64(speed)) + "/s"
		if j.state == "running" {
			eta := int(math.Ceil(float64(j.Total-done) / speed))
			s.ETASeconds = &eta
		}
	}
	return s
}

func newJobID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// DownloadMedia previews (size, estimated time) or, with confirm, starts saving
// a message's photo or file into the download folder in the background.
func (c *Client) DownloadMedia(args DownloadMediaArguments) (*mcp.ToolResponse, error) {
	if c.downloadDir == "" {
		return nil, errors.New("download folder is not configured")
	}
	if args.File != "" {
		if _, err := exportPath(c.downloadDir, args.File); err != nil {
			return nil, err
		}
	}

	var (
		file *mediaFile
		path string
	)
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		m, _, f, err := c.mediaMessage(ctx, api, args.Chat, args.MessageID, true)
		if err != nil {
			return err
		}
		if f.size > c.downloadMax {
			return fmt.Errorf("refused: the file is %s, over the %s download limit (TG_DOWNLOAD_MAX_MB)", humanSize(f.size), humanSize(c.downloadMax))
		}
		name := args.File
		if name == "" {
			kind, id := peerKindID(m.PeerID)
			name = fmt.Sprintf("telegram_%d_%d%s", markedID(kind, id), m.ID, fileExt(f))
		}
		file = f
		path, err = exportPath(c.downloadDir, name)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to download media: %w", err)
	}

	if !args.Confirm {
		secs, basis := c.downloads.estimate(file.size)
		name := file.name
		if name == "" {
			name = filepath.Base(path)
		}
		return jsonResponse(DownloadPreview{
			Status: "needs_confirmation", FileName: name, Size: file.size, SizeHuman: humanSize(file.size),
			EstimatedSeconds: secs, Estimate: humanDuration(secs), EstimateBasis: basis, SaveAs: path,
			Next: "Tell the user the size and estimated time; when they agree, call tg_download_media again with confirm=true. Check progress with tg_download_status.",
		})
	}

	c.downloads.mu.Lock()
	if c.downloads.jobs == nil {
		c.downloads.jobs = map[string]*downloadJob{}
	}
	if c.downloads.running() >= maxRunningDownloads {
		c.downloads.mu.Unlock()
		return nil, fmt.Errorf("refused: %d downloads are already running; wait for one (tg_download_status) or cancel it", maxRunningDownloads)
	}
	ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	job := &downloadJob{ID: newJobID(), Chat: args.Chat, MessageID: args.MessageID, Path: path, Total: file.size,
		Started: time.Now(), state: "running", cancel: cancel}
	c.downloads.jobs[job.ID] = job
	c.downloads.mu.Unlock()

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer cancel()
		res, err := c.runDownload(ctx, job, file)
		job.mu.Lock()
		job.finished = time.Now()
		switch {
		case err == nil:
			job.state, job.result = "done", res
			if el := job.finished.Sub(job.Started).Seconds(); el > 0 && res.Size >= 256<<10 {
				c.downloads.mu.Lock()
				c.downloads.speed = float64(res.Size) / el
				c.downloads.mu.Unlock()
			}
		case errors.Is(err, context.Canceled):
			job.state, job.err = "cancelled", "cancelled"
		default:
			job.state, job.err = "failed", truncate(err.Error(), 300)
		}
		job.mu.Unlock()
	}()

	select {
	case <-finished:
	case <-time.After(downloadWaitInline):
	}
	return jsonResponse(job.status())
}

func (c *Client) runDownload(ctx context.Context, job *downloadJob, file *mediaFile) (*DownloadResult, error) {
	_, api, err := c.connect()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.downloadDir, 0700); err != nil {
		return nil, fmt.Errorf("create download folder: %w", err)
	}
	tmp, err := os.CreateTemp(c.downloadDir, "download-*.part")
	if err != nil {
		return nil, fmt.Errorf("create file: %w", err)
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	pw := &progressWriter{w: tmp, h: sha256.New(), job: job, max: c.downloadMax}
	// Parts come from Telegram's own data centers (CDN is not used), where
	// MTProto already authenticates every response, so per-part hashes
	// (needed only for untrusted CDN servers) are not fetched.
	if _, err := newDownloader().Download(api, file.location).Stream(ctx, pw); err != nil {
		if errors.Is(err, errTooLarge) {
			return nil, fmt.Errorf("the file is over the %s download limit (TG_DOWNLOAD_MAX_MB)", humanSize(c.downloadMax))
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("download: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Chmod(tmp.Name(), 0600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), job.Path); err != nil {
		return nil, fmt.Errorf("save file: %w", err)
	}
	return &DownloadResult{File: job.Path, Size: pw.size, SHA256: hex.EncodeToString(pw.h.Sum(nil)),
		MimeType: file.mime, OriginalName: file.name, Seconds: math.Round(time.Since(job.Started).Seconds()*10) / 10}, nil
}

// ---- tg_download_status / tg_cancel_download ----

type DownloadJobArguments struct {
	JobID string `json:"job_id,omitempty" jsonschema:"description=Job id from tg_download_media. Empty: all downloads of this session"`
}

type DownloadStatusResponse struct {
	Results []DownloadStatus `json:"results"`
}

// DownloadStatus shows progress, speed and time left of downloads.
func (c *Client) DownloadStatus(args DownloadJobArguments) (*mcp.ToolResponse, error) {
	c.downloads.mu.Lock()
	var jobs []*downloadJob
	for id, j := range c.downloads.jobs {
		if args.JobID == "" || args.JobID == id {
			jobs = append(jobs, j)
		}
	}
	c.downloads.mu.Unlock()
	if args.JobID != "" && len(jobs) == 0 {
		return nil, fmt.Errorf("no download with job_id %q", args.JobID)
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].Started.After(jobs[j].Started) })
	rsp := DownloadStatusResponse{Results: []DownloadStatus{}}
	for _, j := range jobs {
		rsp.Results = append(rsp.Results, j.status())
	}
	return jsonResponse(rsp)
}

type CancelDownloadArguments struct {
	JobID string `json:"job_id" jsonschema:"required,description=Job id from tg_download_media"`
}

// CancelDownload stops a running download; the partial file is deleted.
func (c *Client) CancelDownload(args CancelDownloadArguments) (*mcp.ToolResponse, error) {
	c.downloads.mu.Lock()
	j, ok := c.downloads.jobs[args.JobID]
	c.downloads.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("no download with job_id %q", args.JobID)
	}
	j.cancel()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if j.status().Status != "running" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return jsonResponse(j.status())
}
